package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

type fileRepository struct{ db *gorm.DB }

// NewFileRepository monta o repository de arquivos.
func NewFileRepository(db *gorm.DB) repository.FileRepository {
	return &fileRepository{db: db}
}

func (r *fileRepository) Create(ctx context.Context, f *entity.File) error {
	if err := r.db.WithContext(ctx).Create(f).Error; err != nil {
		if isUniqueViolation(err) {
			// storage_key e UNIQUE. Como ela carrega um uuid gerado agora, colidir e
			// praticamente impossivel — mas se acontecer, e conflito, nao 500.
			return derr.Conflict("arquivo ja registrado",
				derr.Detail{Field: "storage_key", Code: "duplicated"}).WithCause(err)
		}
		return fmt.Errorf("registrar arquivo: %w", err)
	}
	return nil
}

func (r *fileRepository) Get(ctx context.Context, id uuid.UUID) (*entity.File, error) {
	var f entity.File
	err := r.db.WithContext(ctx).
		Where("id = ? AND deleted_at IS NULL", id).
		Take(&f).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, derr.NotFound("arquivo nao encontrado").WithCause(err)
		}
		return nil, fmt.Errorf("buscar arquivo: %w", err)
	}
	return &f, nil
}

func (r *fileRepository) SoftDelete(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Model(&entity.File{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Update("deleted_at", gorm.Expr("NOW()"))
	if res.Error != nil {
		return fmt.Errorf("apagar arquivo: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return derr.NotFound("arquivo nao encontrado")
	}
	return nil
}
