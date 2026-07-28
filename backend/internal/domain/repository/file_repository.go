package repository

import (
	"context"

	"github.com/google/uuid"

	"planograma/backend/internal/domain/entity"
)

// FileRepository persiste o metadado dos arquivos. O conteudo fica no storage.
type FileRepository interface {
	Create(ctx context.Context, f *entity.File) error

	// Get devolve o metadado. Apagado (soft delete) responde derr.NotFound.
	Get(ctx context.Context, id uuid.UUID) (*entity.File, error)

	// SoftDelete marca deleted_at. O conteudo no storage e removido pelo service.
	SoftDelete(ctx context.Context, id uuid.UUID) error
}
