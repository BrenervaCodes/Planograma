package handler_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/platform"
)

// Cabecalhos reais de cada formato. A deteccao e por **magic bytes**, entao o teste
// tem que usar bytes de verdade — nao o header Content-Type nem a extensao.
var (
	pngHeader  = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	jpegHeader = []byte{0xFF, 0xD8, 0xFF, 0xE0}
	gifHeader  = []byte("GIF89a")
	elfHeader  = []byte{0x7F, 'E', 'L', 'F', 2, 1, 1, 0}
	pdfHeader  = []byte("%PDF-1.7\n")
)

func webpBytes(payload int) []byte {
	// RIFF....WEBPVP8 — o formato que o http.DetectContentType reconhece.
	b := []byte("RIFF")
	b = append(b, 0, 0, 0, 0)
	b = append(b, "WEBPVP8 "...)
	return append(b, bytes.Repeat([]byte{0}, payload)...)
}

func pngOf(size int) []byte {
	return append(append([]byte{}, pngHeader...), bytes.Repeat([]byte{0x42}, size)...)
}

// uploadFile monta um multipart com o campo "file".
func (a *api) uploadFile(t *testing.T, cookie *http.Cookie, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	require.NoError(t, err)
	_, err = part.Write(content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/files", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.RemoteAddr = "203.0.113.10:12345"
	if cookie != nil {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

// Criterio de aceite da F5: upload de PNG -> 201 com file_url.
func TestUpload_PNG201ComFileURL(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	rec := a.uploadFile(t, cookie, "foto.png", pngOf(2000))

	require.Equal(t, http.StatusCreated, rec.Code, "corpo: %s", rec.Body.String())

	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))

	// O formato `{ "file_url": ... }` e intencional: replica o UploadFile do
	// base44Client, para products.photo continuar indo direto para <img src>.
	require.Contains(t, body, "file_url")
	assert.Len(t, body, 1, "so file_url, como o base44Client devolve")
	assert.Contains(t, body["file_url"], "/api/files/")
	assert.True(t, strings.HasPrefix(body["file_url"], "http://"), "URL absoluta: o front esta em outra origem")

	// A chave interna do storage nunca vai para a resposta.
	assert.NotContains(t, rec.Body.String(), "storage_key")
	assert.NotContains(t, rec.Body.String(), ".png")
}

func TestUpload_FormatosAceitos(t *testing.T) {
	casos := map[string][]byte{
		"png":  pngOf(100),
		"jpeg": append(append([]byte{}, jpegHeader...), bytes.Repeat([]byte{1}, 100)...),
		"webp": webpBytes(100),
	}

	for nome, content := range casos {
		t.Run(nome, func(t *testing.T) {
			a := newAPI(t, apiOptions{})
			_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

			rec := a.uploadFile(t, cookie, "arquivo."+nome, content)
			assert.Equal(t, http.StatusCreated, rec.Code, "corpo: %s", rec.Body.String())
		})
	}
}

// Criterio de aceite da F5: arquivo `.png` com conteudo de executavel -> 400.
//
// A extensao e o header Content-Type sao escolhidos pelo cliente; o que decide e o
// conteudo.
func TestUpload_ExtensaoMenteSobreOConteudo400(t *testing.T) {
	casos := map[string][]byte{
		"executavel ELF":          elfHeader,
		"pdf":                     pdfHeader,
		"gif (fora da whitelist)": gifHeader,
		"texto puro":              []byte("isto e so um texto, nao uma imagem"),
		"script":                  []byte("#!/bin/sh\nrm -rf /\n"),
		"zip":                     {'P', 'K', 3, 4, 0, 0},
	}

	for nome, content := range casos {
		t.Run(nome, func(t *testing.T) {
			a := newAPI(t, apiOptions{})
			_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

			// Nome e extensao de imagem, conteudo nao.
			rec := a.uploadFile(t, cookie, "inocente.png", content)

			require.Equal(t, http.StatusBadRequest, rec.Code, "corpo: %s", rec.Body.String())

			var body platform.ErrorBody
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, "validation_error", body.Error)
			require.NotEmpty(t, body.Details)
			assert.Equal(t, "unsupported_type", body.Details[0].Code)

			// Nada foi gravado: a rejeicao acontece antes de escrever no disco.
			assert.Empty(t, a.storageKeys(t), "nenhum arquivo pode ter sido gravado")
		})
	}
}

// Criterio de aceite da F5: arquivo acima do limite -> 413.
func TestUpload_AcimaDoLimite413(t *testing.T) {
	const limite = 4096
	a := newAPI(t, apiOptions{uploadBytes: limite})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	rec := a.uploadFile(t, cookie, "grande.png", pngOf(limite*2))

	require.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, "corpo: %s", rec.Body.String())

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "payload_too_large", body.Error)
	require.NotEmpty(t, body.Details)
	assert.Equal(t, "too_large", body.Details[0].Code)
	assert.Equal(t, int64(limite), body.Details[0].Count)

	// Abaixo do limite passa.
	rec = a.uploadFile(t, cookie, "pequena.png", pngOf(100))
	assert.Equal(t, http.StatusCreated, rec.Code)
}

// Criterio de aceite da F5: o file_url abre logado e da 401 deslogado.
func TestGetArquivo_ExigeSessao(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	content := pngOf(500)
	rec := a.uploadFile(t, cookie, "foto.png", content)
	require.Equal(t, http.StatusCreated, rec.Code)

	path := filePathFrom(t, rec)

	// Logado: 200 com o conteudo exato e o content-type que **nos** detectamos.
	logado := a.do(t, http.MethodGet, path, "", cookie)
	require.Equal(t, http.StatusOK, logado.Code)
	assert.Equal(t, "image/png", logado.Header().Get("Content-Type"))
	assert.Equal(t, content, logado.Body.Bytes(), "o conteudo volta byte a byte")
	assert.Equal(t, "inline", logado.Header().Get("Content-Disposition"))
	assert.Contains(t, logado.Header().Get("Cache-Control"), "private",
		"a resposta depende da sessao: nenhum cache compartilhado pode guardar")

	// Deslogado: 401, e nenhum byte do arquivo na resposta.
	deslogado := a.do(t, http.MethodGet, path, "")
	require.Equal(t, http.StatusUnauthorized, deslogado.Code)
	assert.NotContains(t, deslogado.Body.String(), string(pngHeader))
}

// Um viewer nao envia arquivo (nao tem file:write) mas **precisa** ver a foto do
// produto.
func TestArquivo_ViewerLeMasNaoEnvia(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, editor := a.loginAs(t, authz.RoleEditor, "editor@example.com")
	_, viewer := a.loginAs(t, authz.RoleViewer, "viewer@example.com")

	rec := a.uploadFile(t, editor, "foto.png", pngOf(100))
	require.Equal(t, http.StatusCreated, rec.Code)
	path := filePathFrom(t, rec)

	assert.Equal(t, http.StatusOK, a.do(t, http.MethodGet, path, "", viewer).Code,
		"viewer tem que conseguir ver a imagem")
	assert.Equal(t, http.StatusForbidden, a.uploadFile(t, viewer, "x.png", pngOf(100)).Code,
		"viewer nao tem file:write")
}

func TestUpload_SemSessao401(t *testing.T) {
	a := newAPI(t, apiOptions{})
	assert.Equal(t, http.StatusUnauthorized, a.uploadFile(t, nil, "foto.png", pngOf(100)).Code)
}

func TestUpload_CampoErradoOuVazio400(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	// Campo com outro nome.
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("arquivo", "foto.png")
	require.NoError(t, err)
	_, err = part.Write(pngOf(100))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/files", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	var errBody platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errBody))
	assert.Equal(t, "file", errBody.Details[0].Field)

	// Arquivo vazio.
	assert.Equal(t, http.StatusBadRequest, a.uploadFile(t, cookie, "vazio.png", nil).Code)
}

// O nome vindo do cliente e guardado, mas limpo: nao decide caminho e nao pode
// carregar componente de diretorio nem caractere de controle.
func TestUpload_NomeDoClienteESanitizado(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	rec := a.uploadFile(t, cookie, "../../etc/passwd.png", pngOf(100))
	require.Equal(t, http.StatusCreated, rec.Code)

	// A chave gerada nunca deriva do nome do cliente.
	keys := a.storageKeys(t)
	require.Len(t, keys, 1)
	assert.NotContains(t, keys[0], "passwd")
	assert.NotContains(t, keys[0], "..")
	assert.Regexp(t, `^\d{4}/\d{2}/[0-9a-f-]{36}\.png$`, keys[0],
		"a chave e {yyyy}/{mm}/{uuid}.{ext}, gerada pelo servidor")
}

func TestDeleteArquivo_DonoEAdminSim_OutroNao(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, dono := a.loginAs(t, authz.RoleEditor, "dono@example.com")
	_, outro := a.loginAs(t, authz.RoleEditor, "outro@example.com")
	_, admin := a.loginAs(t, authz.RoleAdmin, "admin@example.com")

	// Outro editor nao apaga: 404, nao 403 — um 403 confirmaria que o arquivo existe.
	rec := a.uploadFile(t, dono, "a.png", pngOf(100))
	require.Equal(t, http.StatusCreated, rec.Code)
	path := filePathFrom(t, rec)
	assert.Equal(t, http.StatusNotFound, a.do(t, http.MethodDelete, path, "", outro).Code)
	assert.Equal(t, http.StatusOK, a.do(t, http.MethodGet, path, "", dono).Code,
		"o arquivo continua la")

	// O dono apaga.
	assert.Equal(t, http.StatusNoContent, a.do(t, http.MethodDelete, path, "", dono).Code)
	assert.Equal(t, http.StatusNotFound, a.do(t, http.MethodGet, path, "", dono).Code)
	assert.Empty(t, a.storageKeys(t), "o conteudo sai do disco junto")

	// O admin apaga o arquivo de outro.
	rec = a.uploadFile(t, dono, "b.png", pngOf(100))
	require.Equal(t, http.StatusCreated, rec.Code)
	path = filePathFrom(t, rec)
	assert.Equal(t, http.StatusNoContent, a.do(t, http.MethodDelete, path, "", admin).Code)
}

func TestArquivo_IDInexistenteOuMalformado404(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	for _, path := range []string{
		"/api/files/" + uuid.New().String(),
		"/api/files/nao-e-uuid",
	} {
		assert.Equal(t, http.StatusNotFound, a.do(t, http.MethodGet, path, "", cookie).Code, path)
		assert.Equal(t, http.StatusNotFound, a.do(t, http.MethodDelete, path, "", cookie).Code, path)
	}
}

// O checksum e o tamanho gravados batem com o conteudo enviado.
func TestUpload_ChecksumETamanho(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	content := pngOf(1234)
	rec := a.uploadFile(t, cookie, "foto.png", content)
	require.Equal(t, http.StatusCreated, rec.Code)

	files := a.storedFiles(t)
	require.Len(t, files, 1)
	f := files[0]

	assert.Equal(t, int64(len(content)), f.SizeBytes)
	assert.Len(t, f.Checksum, 64, "sha256 em hex")
	assert.Equal(t, "image/png", f.ContentType)
	assert.Equal(t, "foto.png", f.OriginalName)
}

// O que o storage entregou e byte a byte o que entrou.
func TestUpload_ConteudoIntegro(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	content := pngOf(50_000)
	rec := a.uploadFile(t, cookie, "grande.png", content)
	require.Equal(t, http.StatusCreated, rec.Code)

	got := a.do(t, http.MethodGet, filePathFrom(t, rec), "", cookie)
	require.Equal(t, http.StatusOK, got.Code)
	assert.True(t, bytes.Equal(content, got.Body.Bytes()))
}

// filePathFrom extrai o caminho do file_url devolvido pelo upload.
func filePathFrom(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()

	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	url := body["file_url"]
	idx := strings.Index(url, "/api/files/")
	require.GreaterOrEqual(t, idx, 0, "file_url inesperado: %s", url)
	return url[idx:]
}
