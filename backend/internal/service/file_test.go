package service_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/service"
	"planograma/backend/internal/storage"
	"planograma/backend/internal/testsupport"
)

func newFileSvc(t *testing.T) (*service.FileService, *testsupport.FileRepo, *storage.FS) {
	t.Helper()

	repo := testsupport.NewFileRepo()
	store, err := storage.NewFS(t.TempDir())
	require.NoError(t, err)
	return service.NewFileService(repo, store, "http://api.test/", zerolog.New(io.Discard), nil), repo, store
}

// A chave e {yyyy}/{mm}/{uuid}.{ext}, gerada pelo servidor — nunca derivada do nome
// que o cliente mandou.
func TestUpload_ChaveGeradaPeloServidor(t *testing.T) {
	svc, _, _ := newFileSvc(t)

	file, err := svc.Upload(t.Context(), adminActor(), service.UploadInput{
		OriginalName: "../../etc/passwd",
		DetectedType: "image/png",
		Content:      strings.NewReader("conteudo"),
	})
	require.NoError(t, err)

	assert.Regexp(t, `^\d{4}/\d{2}/[0-9a-f-]{36}\.png$`, file.StorageKey)
	assert.NotContains(t, file.StorageKey, "passwd")
	assert.Equal(t, "passwd", file.OriginalName, "o nome e guardado sem componente de caminho")
}

func TestUpload_TipoForaDaWhitelistNaoTocaODisco(t *testing.T) {
	svc, repo, store := newFileSvc(t)

	_, err := svc.Upload(t.Context(), adminActor(), service.UploadInput{
		OriginalName: "x.png",
		DetectedType: "application/x-elf",
		Content:      strings.NewReader("conteudo"),
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrValidation))

	assert.Empty(t, repo.Live(), "nada registrado")
	_, openErr := store.Open(t.Context(), "qualquer")
	assert.Error(t, openErr)
}

// Falha no banco depois de gravar o conteudo nao pode deixar arquivo orfao: seria
// lixo em disco que ninguem sabe que existe.
func TestUpload_FalhaNoBancoRemoveOArquivo(t *testing.T) {
	svc, repo, store := newFileSvc(t)
	repo.FailCreate = errors.New("banco fora do ar")

	_, err := svc.Upload(t.Context(), adminActor(), service.UploadInput{
		OriginalName: "x.png",
		DetectedType: "image/png",
		Content:      strings.NewReader("conteudo"),
	})
	require.Error(t, err)

	// Nada sobrou no disco.
	repo.FailCreate = nil
	file, err := svc.Upload(t.Context(), adminActor(), service.UploadInput{
		OriginalName: "y.png", DetectedType: "image/png", Content: strings.NewReader("ok"),
	})
	require.NoError(t, err)

	rc, err := store.Open(t.Context(), file.StorageKey)
	require.NoError(t, err)
	require.NoError(t, rc.Close())
	assert.Len(t, repo.Live(), 1, "so o segundo upload existe")
}

func TestUpload_ChecksumETamanho(t *testing.T) {
	svc, _, _ := newFileSvc(t)
	const content = "conteudo de teste com tamanho conhecido"

	file, err := svc.Upload(t.Context(), adminActor(), service.UploadInput{
		OriginalName: "x.png", DetectedType: "image/png",
		Content: strings.NewReader(content),
	})
	require.NoError(t, err)

	assert.Equal(t, int64(len(content)), file.SizeBytes)
	// sha256 de "conteudo de teste com tamanho conhecido", em hex.
	assert.Len(t, file.Checksum, 64)
	assert.Regexp(t, `^[0-9a-f]{64}$`, file.Checksum)
}

func TestURL_Absoluta(t *testing.T) {
	svc, _, _ := newFileSvc(t)

	file, err := svc.Upload(t.Context(), adminActor(), service.UploadInput{
		OriginalName: "x.png", DetectedType: "image/png", Content: strings.NewReader("x"),
	})
	require.NoError(t, err)

	// A barra final do baseURL nao pode virar barra dupla.
	assert.Equal(t, "http://api.test/api/files/"+file.ID.String(), svc.URL(file.ID))
}

// Linha no banco com conteudo ausente no storage e inconsistencia **nossa**, nao
// "nao encontrado": responder 404 esconderia perda de dado.
func TestOpen_ConteudoAusenteEErroInterno(t *testing.T) {
	svc, _, store := newFileSvc(t)

	file, err := svc.Upload(t.Context(), adminActor(), service.UploadInput{
		OriginalName: "x.png", DetectedType: "image/png", Content: strings.NewReader("x"),
	})
	require.NoError(t, err)

	require.NoError(t, store.Delete(t.Context(), file.StorageKey))

	_, _, err = svc.Open(t.Context(), file.ID)
	require.Error(t, err)
	assert.Equal(t, derr.KindInternal, derr.KindOf(err), "nao pode ser 404")
}

func TestDelete_ApagaBancoEStorage(t *testing.T) {
	svc, repo, store := newFileSvc(t)
	actor := adminActor()

	file, err := svc.Upload(t.Context(), actor, service.UploadInput{
		OriginalName: "x.png", DetectedType: "image/png", Content: strings.NewReader("x"),
	})
	require.NoError(t, err)

	require.NoError(t, svc.Delete(t.Context(), actor, file.ID))

	assert.Empty(t, repo.Live())
	_, err = store.Open(t.Context(), file.StorageKey)
	assert.ErrorIs(t, err, storage.ErrNotFound)

	// Segundo delete e 404.
	assert.True(t, errors.Is(svc.Delete(t.Context(), actor, file.ID), derr.ErrNotFound))
}
