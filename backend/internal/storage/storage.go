// Package storage guarda o conteudo dos arquivos enviados.
//
// Uma unica implementacao (disco local), sem factory: o §2 decidiu nao ter cloud
// nem MinIO. Quando existir outro backend, a interface esta aqui — mas inventar a
// abstracao de escolha antes de existir a segunda implementacao e complexidade sem
// demanda.
package storage

import (
	"context"
	"errors"
	"io"
)

// ErrNotFound e devolvido por Open e Delete quando a chave nao existe.
var ErrNotFound = errors.New("arquivo nao encontrado no storage")

// Storage e o contrato de armazenamento de conteudo.
//
// A chave e **sempre gerada pelo servidor** (`{yyyy}/{mm}/{uuid}.{ext}`), nunca
// derivada do nome que o cliente mandou — senao `../../etc/passwd` seria um nome de
// arquivo valido.
type Storage interface {
	// Put grava o conteudo de r sob key e devolve quantos bytes foram escritos.
	Put(ctx context.Context, key string, r io.Reader) (int64, error)

	// Open abre o conteudo para leitura. Quem chama fecha.
	Open(ctx context.Context, key string) (io.ReadCloser, error)

	// Delete remove o conteudo. Chave inexistente devolve ErrNotFound.
	Delete(ctx context.Context, key string) error
}
