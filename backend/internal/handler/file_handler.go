package handler

import (
	"bufio"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/rs/zerolog"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/platform"
	"planograma/backend/internal/service"
)

// sniffLen e quantos bytes o http.DetectContentType examina.
const sniffLen = 512

// multipartMemory e quanto do multipart fica em memoria antes de ir para arquivo
// temporario. O corte do MaxBytesReader (MAX_UPLOAD_BYTES) ja limita o total, entao
// isto so decide memoria contra disco.
const multipartMemory = 1 << 20

// FileHandler expoe upload, leitura e remocao de arquivo.
type FileHandler struct {
	files    *service.FileService
	maxBytes int64
}

func NewFileHandler(files *service.FileService, maxBytes int64) *FileHandler {
	return &FileHandler{files: files, maxBytes: maxBytes}
}

// Create recebe um multipart com o campo "file".
//
// A resposta e `{ "file_url": ... }` — formato **intencional**, replicando o
// `UploadFile` do base44Client, para `products.photo` continuar indo direto para
// `<img src>`.
func (h *FileHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor, ok := authz.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, errNoActor())
		return
	}

	// O corte por tamanho vem **antes** de qualquer leitura do corpo. O limite por
	// rota (MAX_UPLOAD_BYTES) e aplicado pelo middleware; este e cinto e suspensorio
	// para o caso de alguem registrar a rota sem ele.
	r.Body = http.MaxBytesReader(w, r.Body, h.maxBytes)

	// ParseMultipartForm explicito para o teto de memoria ser o nosso, e nao os
	// 32 MB que o FormFile usaria por default.
	//
	// gosec G120 marca todo ParseMultipartForm como "unbounded". Aqui nao e: o
	// MaxBytesReader acima limita o corpo inteiro a MAX_UPLOAD_BYTES, e este
	// parametro so decide quanto fica em memoria antes de ir para arquivo temporario.
	if err := r.ParseMultipartForm(multipartMemory); err != nil { //nolint:gosec // corpo limitado pelo MaxBytesReader acima
		platform.WriteError(w, r, h.translateFormError(err))
		return
	}

	part, header, err := r.FormFile("file")
	if err != nil {
		platform.WriteError(w, r, h.translateFormError(err))
		return
	}
	log := zerolog.Ctx(r.Context())
	defer func() {
		if err := part.Close(); err != nil {
			log.Warn().Err(err).Msg("falha ao fechar o arquivo enviado")
		}
	}()

	// Deteccao por **magic bytes**, nao pelo header Content-Type nem pela extensao:
	// as duas coisas quem escolhe e o cliente. O bufio devolve os bytes examinados
	// para o comeco do stream, entao nada e perdido.
	buffered := bufio.NewReaderSize(part, sniffLen)
	head, err := buffered.Peek(sniffLen)
	if err != nil && !errors.Is(err, io.EOF) {
		platform.WriteError(w, r, h.translateFormError(err))
		return
	}
	if len(head) == 0 {
		platform.WriteError(w, r, derr.Validation("arquivo vazio",
			derr.Detail{Field: "file", Code: "empty"}))
		return
	}

	file, err := h.files.Upload(r.Context(), actor, service.UploadInput{
		OriginalName: header.Filename,
		DetectedType: http.DetectContentType(head),
		Content:      buffered,
	})
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}

	platform.WriteJSON(w, r, http.StatusCreated, map[string]string{
		"file_url": h.files.URL(file.ID),
	})
}

// Get streama o conteudo. A sessao e validada pelo middleware **antes** de chegar
// aqui; o diretorio de upload nunca e servido como estatico publico.
func (h *FileHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		platform.WriteError(w, r, derr.NotFound("arquivo nao encontrado").WithCause(err))
		return
	}

	file, content, err := h.files.Open(r.Context(), id)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	log := zerolog.Ctx(r.Context())
	defer func() {
		if err := content.Close(); err != nil {
			log.Warn().Err(err).Msg("falha ao fechar o conteudo do arquivo")
		}
	}()

	// O content-type e o que **nos** detectamos por magic bytes na hora do upload,
	// nunca o que o cliente declarou. Com o nosniff global, o navegador nao
	// reinterpreta.
	w.Header().Set("Content-Type", file.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(file.SizeBytes, 10))
	// inline sem filename: e imagem para <img src>, e nao ha nome vindo do cliente
	// no header — um nome com CRLF seria injecao de header.
	w.Header().Set("Content-Disposition", "inline")
	// Privado: a resposta depende da sessao, entao nenhum cache compartilhado pode
	// guardar.
	w.Header().Set("Cache-Control", "private, max-age=300")

	if _, err := io.Copy(w, content); err != nil {
		// O status 200 ja foi enviado; nao ha como corrigir a resposta.
		log.Error().Err(err).Str("file_id", id.String()).Msg("falha ao streamar o arquivo")
	}
}

// Delete remove o arquivo. Dono ou admin; qualquer outro recebe 404.
func (h *FileHandler) Delete(w http.ResponseWriter, r *http.Request) {
	actor, ok := authz.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, errNoActor())
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		platform.WriteError(w, r, derr.NotFound("arquivo nao encontrado").WithCause(err))
		return
	}

	if err := h.files.Delete(r.Context(), actor, id); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusNoContent, nil)
}

// translateFormError converte o erro de leitura do multipart em erro de dominio.
func (h *FileHandler) translateFormError(err error) error {
	// Estouro de tamanho e 413, nao 400: o cliente precisa saber que o problema e o
	// tamanho, nao o formato.
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return (&derr.Error{
			Kind: derr.KindPayloadTooLarge,
			Msg:  "arquivo maior que o limite",
			Details: []derr.Detail{{
				Field: "file", Code: "too_large", Count: h.maxBytes,
			}},
		}).WithCause(err)
	}

	if errors.Is(err, http.ErrMissingFile) {
		return derr.Validation("envie o arquivo no campo \"file\"",
			derr.Detail{Field: "file", Code: "required"}).WithCause(err)
	}

	return derr.Validation("multipart invalido",
		derr.Detail{Field: "file", Code: "invalid"}).WithCause(err)
}
