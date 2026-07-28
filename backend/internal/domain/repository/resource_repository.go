package repository

import (
	"context"

	"github.com/google/uuid"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/entity"
)

// ResourceRepository e o CRUD comum de um recurso escopavel com soft delete.
//
// Generico de proposito: stores, equipment e products tem o mesmo formato de
// listagem, escrita e remocao, variando so o Spec. Tres repositories quase iguais
// seriam tres lugares para esquecer o `deleted_at IS NULL` ou o escopo por loja.
type ResourceRepository[T any] interface {
	// List filtra por escopo do ator, `deleted_at IS NULL`, busca e filtros,
	// ordenando **no banco**.
	List(ctx context.Context, actor authz.Actor, q entity.ListQuery) ([]T, error)

	// Get devolve o recurso. Fora do escopo do ator responde derr.NotFound — nunca
	// Forbidden, que confirmaria que o recurso existe.
	Get(ctx context.Context, actor authz.Actor, id uuid.UUID) (*T, error)

	// Create grava as colunas de changes, mais created_by/updated_by.
	Create(ctx context.Context, actor authz.Actor, changes entity.Changes) (*T, error)

	// Update aplica changes com version = version + 1 e updated_by no mesmo UPDATE.
	Update(ctx context.Context, actor authz.Actor, id uuid.UUID, changes entity.Changes) (*T, error)

	// Delete conta as dependencias e, se houver alguma, devolve derr.Conflict com a
	// contagem. Sem dependencia, marca deleted_at — ou remove a linha, quando o Spec
	// declara HardDelete. Contagem e remocao acontecem na mesma transacao, senao uma
	// dependencia criada no meio passaria.
	Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error

	// ExistsInScope diz se o id existe e o ator alcanca. Usado pela F6 para validar
	// store_id/equipment_id de um planograma.
	ExistsInScope(ctx context.Context, actor authz.Actor, id uuid.UUID) (bool, error)
}
