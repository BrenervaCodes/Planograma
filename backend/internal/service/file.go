package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/rs/zerolog"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
	"planograma/backend/internal/storage"
)

// maxOriginalNameLen limita o nome vindo do cliente. Ele e guardado e devolvido na
// resposta; sem limite, um nome de 1 MB entraria no banco.
const maxOriginalNameLen = 200

// FileService cuida do upload, da leitura e da remocao de arquivos.
type FileService struct {
	files   repository.FileRepository
	store   storage.Storage
	baseURL string
	log     zerolog.Logger
	now     func() time.Time
}

func NewFileService(
	files repository.FileRepository,
	store storage.Storage,
	baseURL string,
	log zerolog.Logger,
	now func() time.Time,
) *FileService {
	if now == nil {
		now = time.Now
	}
	return &FileService{
		files:   files,
		store:   store,
		baseURL: strings.TrimRight(baseURL, "/"),
		log:     log,
		now:     now,
	}
}

// UploadInput e o que o handler entrega depois de ler o multipart.
//
// DetectedType vem de `http.DetectContentType` sobre os primeiros bytes — o handler
// faz a deteccao porque o service nao conhece net/http; a **regra** (a whitelist)
// e aplicada aqui.
type UploadInput struct {
	OriginalName string
	DetectedType string
	// Content ja tem os bytes usados na deteccao de volta no comeco.
	Content io.Reader
}

// Upload valida o tipo, grava o conteudo e registra o metadado.
func (s *FileService) Upload(ctx context.Context, actor authz.Actor, in UploadInput) (*entity.File, error) {
	ext, ok := entity.AllowedUploadTypes[in.DetectedType]
	if !ok {
		// A rejeicao acontece **antes** de escrever qualquer byte em disco.
		return nil, derr.Validation(
			"tipo de arquivo nao permitido: "+allowedTypesText(),
			derr.Detail{Field: "file", Code: "unsupported_type", Message: in.DetectedType})
	}

	now := s.now()
	id := uuid.New()
	key := fmt.Sprintf("%04d/%02d/%s.%s", now.Year(), int(now.Month()), id, ext)

	// TeeReader: o checksum e calculado no mesmo passe da escrita, sem carregar o
	// arquivo inteiro na memoria.
	hasher := sha256.New()
	size, err := s.store.Put(ctx, key, io.TeeReader(in.Content, hasher))
	if err != nil {
		return nil, derr.Internal("gravar arquivo no storage", err)
	}

	file := &entity.File{
		ID:           id,
		StorageKey:   key,
		OriginalName: sanitizeFileName(in.OriginalName),
		ContentType:  in.DetectedType,
		SizeBytes:    size,
		Checksum:     hex.EncodeToString(hasher.Sum(nil)),
		OwnerUserID:  &actor.UserID,
		CreatedAt:    now,
	}

	if err := s.files.Create(ctx, file); err != nil {
		// Sem isto, uma falha no banco deixaria o conteudo em disco sem nenhuma
		// referencia — lixo que ninguem sabe que existe.
		if delErr := s.store.Delete(ctx, key); delErr != nil {
			s.log.Error().Err(delErr).Str("storage_key", key).
				Msg("falha ao remover arquivo orfao depois de erro no banco")
		}
		return nil, err
	}

	s.log.Info().
		Str("file_id", id.String()).
		Str("actor_id", actor.UserID.String()).
		Str("content_type", file.ContentType).
		Int64("size_bytes", size).
		Msg("arquivo enviado")

	return file, nil
}

// Open devolve o metadado e o conteudo. Quem chama fecha o ReadCloser.
func (s *FileService) Open(ctx context.Context, id uuid.UUID) (*entity.File, io.ReadCloser, error) {
	file, err := s.files.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}

	content, err := s.store.Open(ctx, file.StorageKey)
	if err != nil {
		// Banco com a linha e storage sem o conteudo e inconsistencia **nossa**, nao
		// "nao encontrado". Responder 404 aqui esconderia perda de dado.
		return nil, nil, derr.Internal("conteudo ausente no storage: "+file.StorageKey, err)
	}
	return file, content, nil
}

// Delete remove o arquivo. So o dono ou um admin podem.
func (s *FileService) Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error {
	file, err := s.files.Get(ctx, id)
	if err != nil {
		return err
	}

	if !file.CanBeDeletedBy(actor.UserID, actor.Role == authz.RoleAdmin) {
		// 404, nao 403: um 403 confirmaria que o arquivo existe.
		return derr.NotFound("arquivo nao encontrado")
	}

	// Banco primeiro. Na ordem inversa, uma falha no banco deixaria a linha
	// apontando para conteudo que nao existe mais — pior que um blob orfao, que e
	// inalcancavel.
	if err := s.files.SoftDelete(ctx, id); err != nil {
		return err
	}
	if err := s.store.Delete(ctx, file.StorageKey); err != nil {
		s.log.Warn().Err(err).Str("storage_key", file.StorageKey).
			Msg("metadado apagado, mas o conteudo ficou no storage")
	}

	s.log.Info().
		Str("file_id", id.String()).
		Str("actor_id", actor.UserID.String()).
		Msg("arquivo removido")
	return nil
}

// URL monta o `file_url` da resposta.
//
// Absoluta de proposito: o front roda em outra origem (`:5173` contra `:8080`), e o
// valor vai direto para `<img src>`.
func (s *FileService) URL(id uuid.UUID) string {
	return s.baseURL + "/api/files/" + id.String()
}

// allowedTypesText lista os tipos aceitos, ordenados, para a mensagem de erro.
func allowedTypesText() string {
	types := make([]string, 0, len(entity.AllowedUploadTypes))
	for t := range entity.AllowedUploadTypes {
		types = append(types, t)
	}
	sort.Strings(types)
	return strings.Join(types, ", ")
}

// sanitizeFileName limpa o nome vindo do cliente.
//
// O nome nao decide nada (a chave no storage e gerada pelo servidor), mas e
// guardado e devolvido na resposta. Tira caminho, caractere de controle e corta o
// tamanho.
func sanitizeFileName(name string) string {
	// Corta qualquer componente de caminho, nas duas convencoes.
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}

	var b strings.Builder
	for _, r := range name {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
		if b.Len() >= maxOriginalNameLen {
			break
		}
	}

	clean := strings.TrimSpace(b.String())
	if clean == "" {
		return "sem-nome"
	}
	return clean
}
