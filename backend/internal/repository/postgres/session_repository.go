package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

type sessionRepository struct{ db *gorm.DB }

// NewSessionRepository monta o repository de sessoes.
func NewSessionRepository(db *gorm.DB) repository.SessionRepository {
	return &sessionRepository{db: db}
}

func (r *sessionRepository) Create(ctx context.Context, s *entity.Session) error {
	if err := r.db.WithContext(ctx).Create(s).Error; err != nil {
		return fmt.Errorf("criar sessao: %w", err)
	}
	return nil
}

// sessionUserRow recebe o resultado do join. Os aliases evitam colisao entre
// colunas homonimas das duas tabelas (id, created_at).
type sessionUserRow struct {
	SessionID         uuid.UUID  `gorm:"column:session_id"`
	UserID            uuid.UUID  `gorm:"column:user_id"`
	TokenHash         string     `gorm:"column:token_hash"`
	ExpiresAt         time.Time  `gorm:"column:expires_at"`
	AbsoluteExpiresAt time.Time  `gorm:"column:absolute_expires_at"`
	LastUsedAt        *time.Time `gorm:"column:last_used_at"`
	IP                *string    `gorm:"column:ip"`
	UserAgent         *string    `gorm:"column:user_agent"`
	SessionCreatedAt  time.Time  `gorm:"column:session_created_at"`

	Name           string     `gorm:"column:name"`
	Email          string     `gorm:"column:email"`
	PasswordHash   string     `gorm:"column:password_hash"`
	Role           authz.Role `gorm:"column:role"`
	ScopeAllStores bool       `gorm:"column:scope_all_stores"`
	Status         string     `gorm:"column:status"`
	LastLoginAt    *time.Time `gorm:"column:last_login_at"`
	UserCreatedAt  time.Time  `gorm:"column:user_created_at"`
	UserUpdatedAt  time.Time  `gorm:"column:user_updated_at"`
	UserDeletedAt  *time.Time `gorm:"column:user_deleted_at"`
}

// ip::text porque INET nao mapeia direto para string no driver.
const sessionWithUserQuery = `
SELECT s.id                 AS session_id,
       s.user_id            AS user_id,
       s.token_hash         AS token_hash,
       s.expires_at         AS expires_at,
       s.absolute_expires_at AS absolute_expires_at,
       s.last_used_at       AS last_used_at,
       s.ip::text           AS ip,
       s.user_agent         AS user_agent,
       s.created_at         AS session_created_at,
       u.name               AS name,
       u.email              AS email,
       u.password_hash      AS password_hash,
       u.role               AS role,
       u.scope_all_stores   AS scope_all_stores,
       u.status             AS status,
       u.last_login_at      AS last_login_at,
       u.created_at         AS user_created_at,
       u.updated_at         AS user_updated_at,
       u.deleted_at         AS user_deleted_at
  FROM sessions s
  JOIN users u ON u.id = s.user_id
 WHERE s.token_hash = ?`

func (r *sessionRepository) FindByTokenHashWithUser(
	ctx context.Context, tokenHash string,
) (*entity.Session, *entity.User, error) {
	var row sessionUserRow
	err := r.db.WithContext(ctx).Raw(sessionWithUserQuery, tokenHash).Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, derr.NotFound("sessao nao encontrada").WithCause(err)
		}
		return nil, nil, fmt.Errorf("buscar sessao: %w", err)
	}

	session := &entity.Session{
		ID:                row.SessionID,
		UserID:            row.UserID,
		TokenHash:         row.TokenHash,
		ExpiresAt:         row.ExpiresAt,
		AbsoluteExpiresAt: row.AbsoluteExpiresAt,
		LastUsedAt:        row.LastUsedAt,
		IP:                row.IP,
		UserAgent:         row.UserAgent,
		CreatedAt:         row.SessionCreatedAt,
	}
	user := &entity.User{
		ID:             row.UserID,
		Name:           row.Name,
		Email:          row.Email,
		PasswordHash:   row.PasswordHash,
		Role:           row.Role,
		ScopeAllStores: row.ScopeAllStores,
		Status:         row.Status,
		LastLoginAt:    row.LastLoginAt,
		CreatedAt:      row.UserCreatedAt,
		UpdatedAt:      row.UserUpdatedAt,
		DeletedAt:      row.UserDeletedAt,
	}
	return session, user, nil
}

func (r *sessionRepository) Slide(ctx context.Context, id uuid.UUID, expiresAt, lastUsedAt time.Time) error {
	if err := r.db.WithContext(ctx).Model(&entity.Session{}).
		Where("id = ?", id).
		Updates(map[string]any{"expires_at": expiresAt, "last_used_at": lastUsedAt}).Error; err != nil {
		return fmt.Errorf("renovar sessao: %w", err)
	}
	return nil
}

func (r *sessionRepository) DeleteByTokenHash(ctx context.Context, tokenHash string) error {
	if err := r.db.WithContext(ctx).
		Where("token_hash = ?", tokenHash).
		Delete(&entity.Session{}).Error; err != nil {
		return fmt.Errorf("apagar sessao: %w", err)
	}
	return nil
}

func (r *sessionRepository) DeleteByID(ctx context.Context, id uuid.UUID) error {
	if err := r.db.WithContext(ctx).
		Where("id = ?", id).
		Delete(&entity.Session{}).Error; err != nil {
		return fmt.Errorf("apagar sessao: %w", err)
	}
	return nil
}

func (r *sessionRepository) DeleteAllForUserExcept(ctx context.Context, userID, keepSessionID uuid.UUID) error {
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND id <> ?", userID, keepSessionID).
		Delete(&entity.Session{}).Error; err != nil {
		return fmt.Errorf("apagar outras sessoes: %w", err)
	}
	return nil
}
