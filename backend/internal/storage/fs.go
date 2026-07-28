package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Permissoes do que criamos: diretorio 0o750, arquivo 0o640. Nada legivel para
// "outros" — o diretorio de upload nao e conteudo publico.
const (
	dirPerm  fs.FileMode = 0o750
	filePerm fs.FileMode = 0o640
)

// FS guarda os arquivos em disco, sob Root.
type FS struct{ root string }

// NewFS monta o storage em disco e garante que a raiz existe.
func NewFS(root string) (*FS, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolver UPLOAD_DIR: %w", err)
	}
	if err := os.MkdirAll(abs, dirPerm); err != nil {
		return nil, fmt.Errorf("criar UPLOAD_DIR %s: %w", abs, err)
	}
	return &FS{root: abs}, nil
}

// Root devolve a raiz resolvida. Existe para o log de boot e para os testes.
func (s *FS) Root() string { return s.root }

// resolve traduz a chave em caminho absoluto, **recusando** qualquer forma
// inesperada em vez de normalizar.
//
// A chave e sempre gerada pelo servidor (`{yyyy}/{mm}/{uuid}.{ext}`), entao isto e
// defesa em profundidade. Recusar, e nao normalizar, e a escolha deliberada: um
// `filepath.Clean` transformaria `../../etc/passwd` em algo dentro da raiz e
// gravaria em silencio num caminho que ninguem pediu. Chave com formato estranho e
// bug, e bug tem que aparecer.
func (s *FS) resolve(key string) (string, error) {
	if key == "" {
		return "", fmt.Errorf("%w: chave vazia", ErrNotFound)
	}
	if strings.HasPrefix(key, "/") || strings.HasPrefix(key, `\`) {
		return "", fmt.Errorf("%w: chave absoluta: %q", ErrNotFound, key)
	}
	if filepath.IsAbs(key) || strings.Contains(key, "\x00") {
		return "", fmt.Errorf("%w: chave invalida: %q", ErrNotFound, key)
	}

	for _, segment := range strings.Split(key, "/") {
		switch segment {
		case "", ".", "..":
			return "", fmt.Errorf("%w: segmento invalido em %q", ErrNotFound, key)
		}
		if strings.Contains(segment, `\`) {
			return "", fmt.Errorf("%w: separador invalido em %q", ErrNotFound, key)
		}
	}

	full := filepath.Join(s.root, key)
	// Cinto e suspensorio: mesmo com a validacao acima, o resultado tem que estar
	// dentro da raiz.
	if !strings.HasPrefix(full, s.root+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: chave fora da raiz: %q", ErrNotFound, key)
	}
	return full, nil
}

// Put grava o conteudo. Escreve em arquivo temporario e renomeia: sem isso, uma
// falha no meio deixaria um arquivo truncado com a chave definitiva, e o banco
// apontaria para conteudo incompleto.
func (s *FS) Put(ctx context.Context, key string, r io.Reader) (int64, error) {
	full, err := s.resolve(key)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(full), dirPerm); err != nil {
		return 0, fmt.Errorf("criar diretorio do arquivo: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(full), ".upload-*")
	if err != nil {
		return 0, fmt.Errorf("criar arquivo temporario: %w", err)
	}
	tmpName := tmp.Name()

	// Em qualquer saida por erro, o temporario nao pode ficar para tras.
	committed := false
	defer func() {
		if !committed {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()

	written, err := io.Copy(tmp, r)
	if err != nil {
		return 0, fmt.Errorf("gravar arquivo: %w", err)
	}
	if err := tmp.Chmod(filePerm); err != nil {
		return 0, fmt.Errorf("ajustar permissao: %w", err)
	}
	// Sync antes do rename: garante que o conteudo esta no disco quando a chave
	// definitiva passar a existir.
	if err := tmp.Sync(); err != nil {
		return 0, fmt.Errorf("sincronizar arquivo: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return 0, fmt.Errorf("fechar arquivo: %w", err)
	}
	if err := os.Rename(tmpName, full); err != nil {
		return 0, fmt.Errorf("mover arquivo para a chave definitiva: %w", err)
	}
	committed = true

	_ = ctx // o filesystem local nao tem operacao cancelavel
	return written, nil
}

func (s *FS) Open(_ context.Context, key string) (io.ReadCloser, error) {
	full, err := s.resolve(key)
	if err != nil {
		return nil, err
	}

	// gosec G304: `full` nao vem do cliente — sai de resolve(), que recusa chave
	// absoluta, segmento `..` e qualquer caminho fora da raiz.
	f, err := os.Open(full) //nolint:gosec // caminho validado por resolve()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, key)
		}
		return nil, fmt.Errorf("abrir arquivo: %w", err)
	}
	return f, nil
}

func (s *FS) Delete(_ context.Context, key string) error {
	full, err := s.resolve(key)
	if err != nil {
		return err
	}

	if err := os.Remove(full); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %s", ErrNotFound, key)
		}
		return fmt.Errorf("remover arquivo: %w", err)
	}
	return nil
}

// Compile-time: a implementacao de disco satisfaz a interface.
var _ Storage = (*FS)(nil)
