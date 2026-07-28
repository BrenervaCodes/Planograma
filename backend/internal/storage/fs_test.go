package storage_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/storage"
)

func newFS(t *testing.T) *storage.FS {
	t.Helper()
	s, err := storage.NewFS(t.TempDir())
	require.NoError(t, err)
	return s
}

func TestFS_PutOpenDelete(t *testing.T) {
	s := newFS(t)
	const key = "2026/07/abc.png"
	const content = "conteudo do arquivo"

	n, err := s.Put(t.Context(), key, strings.NewReader(content))
	require.NoError(t, err)
	assert.Equal(t, int64(len(content)), n)

	rc, err := s.Open(t.Context(), key)
	require.NoError(t, err)
	got, err := io.ReadAll(rc)
	require.NoError(t, err)
	require.NoError(t, rc.Close())
	assert.Equal(t, content, string(got))

	require.NoError(t, s.Delete(t.Context(), key))

	_, err = s.Open(t.Context(), key)
	assert.ErrorIs(t, err, storage.ErrNotFound)
	assert.ErrorIs(t, s.Delete(t.Context(), key), storage.ErrNotFound)
}

func TestFS_CriaOsDiretoriosIntermediarios(t *testing.T) {
	s := newFS(t)

	_, err := s.Put(t.Context(), "2026/07/x.png", strings.NewReader("x"))
	require.NoError(t, err)

	info, err := os.Stat(filepath.Join(s.Root(), "2026", "07", "x.png"))
	require.NoError(t, err)
	assert.False(t, info.IsDir())
}

// A chave e gerada pelo servidor, entao isto e defesa em profundidade: se algum dia
// ela passar a vir de outro lugar, o traversal para aqui e nao no filesystem.
func TestFS_RecusaCaminhoQueEscapaDaRaiz(t *testing.T) {
	s := newFS(t)

	chaves := []string{
		"../fora.png",
		"../../etc/passwd",
		"2026/../../fora.png",
		"/etc/passwd",
		"",
	}

	for _, key := range chaves {
		t.Run(key, func(t *testing.T) {
			_, err := s.Put(t.Context(), key, strings.NewReader("x"))
			require.Error(t, err, "Put deveria recusar %q", key)

			_, err = s.Open(t.Context(), key)
			assert.Error(t, err)
			assert.Error(t, s.Delete(t.Context(), key))
		})
	}

	// E nada foi escrito fora da raiz.
	_, err := os.Stat(filepath.Join(filepath.Dir(s.Root()), "fora.png"))
	assert.True(t, errors.Is(err, os.ErrNotExist))
}

// Escreve em temporario e renomeia: sem isso, uma falha no meio deixaria um arquivo
// truncado com a chave definitiva, e o banco apontaria para conteudo incompleto.
func TestFS_FalhaNoMeioNaoDeixaArquivoNaChaveDefinitiva(t *testing.T) {
	s := newFS(t)
	const key = "2026/07/parcial.png"

	_, err := s.Put(t.Context(), key, io.MultiReader(
		strings.NewReader("comeco"),
		&erroringReader{},
	))
	require.Error(t, err)

	_, err = s.Open(t.Context(), key)
	assert.ErrorIs(t, err, storage.ErrNotFound, "a chave definitiva nao pode existir")

	// E nem o temporario ficou para tras.
	entries, err := os.ReadDir(filepath.Join(s.Root(), "2026", "07"))
	require.NoError(t, err)
	assert.Empty(t, entries, "nenhum arquivo temporario pode sobrar")
}

type erroringReader struct{}

func (e *erroringReader) Read([]byte) (int, error) {
	return 0, errors.New("falha simulada de leitura")
}

func TestFS_PermissoesRestritas(t *testing.T) {
	s := newFS(t)
	require.NoError(t, func() error {
		_, err := s.Put(t.Context(), "2026/07/x.png", strings.NewReader("x"))
		return err
	}())

	info, err := os.Stat(filepath.Join(s.Root(), "2026", "07", "x.png"))
	require.NoError(t, err)
	// Nada legivel para "outros": o diretorio de upload nao e conteudo publico.
	assert.Zero(t, info.Mode().Perm()&0o007, "modo %v", info.Mode().Perm())
}

func TestFS_SobrescreveAMesmaChave(t *testing.T) {
	s := newFS(t)
	const key = "2026/07/x.png"

	_, err := s.Put(t.Context(), key, strings.NewReader("primeiro"))
	require.NoError(t, err)
	_, err = s.Put(t.Context(), key, strings.NewReader("segundo"))
	require.NoError(t, err)

	rc, err := s.Open(t.Context(), key)
	require.NoError(t, err)
	got, err := io.ReadAll(rc)
	require.NoError(t, err)
	require.NoError(t, rc.Close())
	assert.Equal(t, "segundo", string(got))
}

func TestNewFS_CriaARaiz(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "nao", "existe", "ainda")

	s, err := storage.NewFS(root)
	require.NoError(t, err)

	info, err := os.Stat(s.Root())
	require.NoError(t, err)
	assert.True(t, info.IsDir())
	assert.True(t, filepath.IsAbs(s.Root()), "a raiz e resolvida para caminho absoluto")
}
