package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"planograma/backend/internal/domain/repository"
)

type userStoreRepository struct{ db *gorm.DB }

// NewUserStoreRepository monta o repository de vinculo usuario <-> loja.
func NewUserStoreRepository(db *gorm.DB) repository.UserStoreRepository {
	return &userStoreRepository{db: db}
}

func (r *userStoreRepository) StoreIDsFor(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.db.WithContext(ctx).
		Table("user_stores").
		Where("user_id = ?", userID).
		Pluck("store_id", &ids).Error
	if err != nil {
		return nil, fmt.Errorf("carregar lojas do usuario: %w", err)
	}
	return ids, nil
}

// Replace troca o conjunto inteiro em transacao: sem isso, uma falha no meio
// deixaria o usuario com escopo parcial — pior que nao ter mexido.
func (r *userStoreRepository) Replace(ctx context.Context, userID uuid.UUID, storeIDs []uuid.UUID) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM user_stores WHERE user_id = ?", userID).Error; err != nil {
			return fmt.Errorf("limpar lojas do usuario: %w", err)
		}
		if len(storeIDs) == 0 {
			return nil
		}

		rows := make([]map[string]any, 0, len(storeIDs))
		seen := make(map[uuid.UUID]struct{}, len(storeIDs))
		for _, id := range storeIDs {
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			rows = append(rows, map[string]any{"user_id": userID, "store_id": id})
		}

		if err := tx.Table("user_stores").Create(rows).Error; err != nil {
			return fmt.Errorf("gravar lojas do usuario: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("substituir lojas do usuario: %w", err)
	}
	return nil
}

func (r *userStoreRepository) ExistingStoreIDs(ctx context.Context, storeIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(storeIDs) == 0 {
		return nil, nil
	}

	var found []uuid.UUID
	err := r.db.WithContext(ctx).
		Table("stores").
		Where("id IN (?) AND deleted_at IS NULL", storeIDs).
		Pluck("id", &found).Error
	if err != nil {
		return nil, fmt.Errorf("verificar lojas existentes: %w", err)
	}
	return found, nil
}
