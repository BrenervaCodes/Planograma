// Package postgres implementa as interfaces de repository sobre GORM.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

// pgUniqueViolation e o SQLSTATE de violacao de unique.
const pgUniqueViolation = "23505"

type userRepository struct{ db *gorm.DB }

// NewUserRepository monta o repository de usuarios.
func NewUserRepository(db *gorm.DB) repository.UserRepository {
	return &userRepository{db: db}
}

func (r *userRepository) Create(ctx context.Context, u *entity.User) error {
	if err := r.db.WithContext(ctx).Create(u).Error; err != nil {
		// Rede de seguranca: mesmo checando antes, duas requisicoes simultaneas
		// com o mesmo e-mail chegam aqui e uma perde na constraint.
		if isUniqueViolation(err) {
			return derr.Conflict("e-mail ja cadastrado",
				derr.Detail{Field: "email", Code: "duplicated"}).WithCause(err)
		}
		return fmt.Errorf("criar usuario: %w", err)
	}
	return nil
}

func (r *userRepository) FindByEmail(ctx context.Context, email string) (*entity.User, error) {
	var u entity.User
	err := r.db.WithContext(ctx).
		Where("email = ? AND deleted_at IS NULL", email).
		Take(&u).Error
	return userOrNotFound(&u, err)
}

func (r *userRepository) FindByID(ctx context.Context, id uuid.UUID) (*entity.User, error) {
	var u entity.User
	err := r.db.WithContext(ctx).
		Where("id = ? AND deleted_at IS NULL", id).
		Take(&u).Error
	return userOrNotFound(&u, err)
}

func (r *userRepository) UpdatePasswordHash(ctx context.Context, id uuid.UUID, hash string) error {
	res := r.db.WithContext(ctx).Model(&entity.User{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]any{"password_hash": hash, "updated_at": gorm.Expr("NOW()")})
	if res.Error != nil {
		return fmt.Errorf("atualizar hash de senha: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return derr.NotFound("usuario nao encontrado")
	}
	return nil
}

func (r *userRepository) TouchLastLogin(ctx context.Context, id uuid.UUID, at time.Time) error {
	if err := r.db.WithContext(ctx).Model(&entity.User{}).
		Where("id = ?", id).
		Update("last_login_at", at).Error; err != nil {
		return fmt.Errorf("atualizar last_login_at: %w", err)
	}
	return nil
}

func (r *userRepository) List(ctx context.Context) ([]entity.User, error) {
	var users []entity.User
	if err := r.db.WithContext(ctx).
		Where("deleted_at IS NULL").
		Order("created_at DESC").
		Find(&users).Error; err != nil {
		return nil, fmt.Errorf("listar usuarios: %w", err)
	}
	return users, nil
}

func (r *userRepository) UpdateAdminFields(ctx context.Context, id uuid.UUID, in repository.AdminFields) error {
	updates := map[string]any{"updated_at": gorm.Expr("NOW()")}
	if in.Role != nil {
		updates["role"] = *in.Role
	}
	if in.ScopeAllStores != nil {
		updates["scope_all_stores"] = *in.ScopeAllStores
	}
	if in.Status != nil {
		updates["status"] = *in.Status
	}

	res := r.db.WithContext(ctx).Model(&entity.User{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(updates)
	if res.Error != nil {
		return fmt.Errorf("atualizar usuario: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return derr.NotFound("usuario nao encontrado")
	}
	return nil
}

func userOrNotFound(u *entity.User, err error) (*entity.User, error) {
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, derr.NotFound("usuario nao encontrado").WithCause(err)
		}
		return nil, fmt.Errorf("buscar usuario: %w", err)
	}
	return u, nil
}

// isUniqueViolation identifica 23505 pelo codigo do driver, nao pelo texto da
// mensagem — comparar string de erro quebra na primeira mudanca de versao ou de
// locale do Postgres.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}
