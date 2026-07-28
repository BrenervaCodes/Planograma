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
}
