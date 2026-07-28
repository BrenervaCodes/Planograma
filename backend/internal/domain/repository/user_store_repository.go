package repository

import (
	"context"

	"github.com/google/uuid"
)

// UserStoreRepository cuida do vinculo usuario <-> loja, usado quando
// scope_all_stores = false.
type UserStoreRepository interface {
	// StoreIDsFor devolve as lojas do usuario. Slice vazio quando nao ha nenhuma.
	StoreIDsFor(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)

	// Replace troca o conjunto de lojas do usuario, em transacao.
	Replace(ctx context.Context, userID uuid.UUID, storeIDs []uuid.UUID) error

	// ExistingStoreIDs devolve, dos ids pedidos, os que existem e nao estao
	// apagados. Quem chama compara com o que pediu para saber o que faltou.
	ExistingStoreIDs(ctx context.Context, storeIDs []uuid.UUID) ([]uuid.UUID, error)
}
