// Package repository declara as interfaces de persistencia. As implementacoes
// vivem em internal/repository/postgres.
package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	"planograma/backend/internal/domain/entity"
)

// UserRepository persiste usuarios. Metodos de busca devolvem derr.NotFound
// quando nada casa — nunca (nil, nil).
type UserRepository interface {
	Create(ctx context.Context, u *entity.User) error

	// FindByEmail busca por e-mail ja normalizado, ignorando apagados.
	FindByEmail(ctx context.Context, email string) (*entity.User, error)
	FindByID(ctx context.Context, id uuid.UUID) (*entity.User, error)

	UpdatePasswordHash(ctx context.Context, id uuid.UUID, hash string) error
	TouchLastLogin(ctx context.Context, id uuid.UUID, at time.Time) error

	// List devolve os usuarios nao apagados, mais novos primeiro. Sem filtro nem
	// paginacao: a tela da F8/L5 e deliberadamente minima, e paginar cedo demais
	// e complexidade sem demanda.
	List(ctx context.Context) ([]entity.User, error)

	// UpdateAdminFields altera os campos que so um admin mexe. Campos nil ficam
	// como estao.
	UpdateAdminFields(ctx context.Context, id uuid.UUID, in AdminFields) error
}

// AdminFields sao as alteracoes administrativas de um usuario. Ponteiro nil
// significa "nao mexe neste campo" — e o que da semantica de PATCH parcial.
type AdminFields struct {
	Role           *string
	ScopeAllStores *bool
	Status         *string
}
