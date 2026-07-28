package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	"planograma/backend/internal/domain/entity"
)

// SessionRepository persiste sessoes opacas.
type SessionRepository interface {
	Create(ctx context.Context, s *entity.Session) error

	// FindByTokenHashWithUser devolve sessao e usuario em **uma** query com
	// join. Duas queries por requisicao autenticada e o dobro de ida e volta no
	// caminho mais quente da API.
	FindByTokenHashWithUser(ctx context.Context, tokenHash string) (*entity.Session, *entity.User, error)

	// Slide grava a renovacao do expires_at. Chamado no maximo uma vez a cada
	// slidingWriteThreshold por sessao.
	Slide(ctx context.Context, id uuid.UUID, expiresAt, lastUsedAt time.Time) error

	DeleteByTokenHash(ctx context.Context, tokenHash string) error
	DeleteByID(ctx context.Context, id uuid.UUID) error

	// DeleteAllForUserExcept derruba as outras sessoes do usuario, mantendo a
	// atual. Usado na troca de senha.
	DeleteAllForUserExcept(ctx context.Context, userID, keepSessionID uuid.UUID) error
}
