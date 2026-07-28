package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/domain/repository"
)

// DevSessionAdapter liga o bypass de desenvolvimento (DEV_AUTO_LOGIN) ao
// AuthService, expondo so tipos primitivos.
//
// Existe para o middleware nao importar `service`: a interface que ele declara fala
// em uuid, string e time, e este adaptador faz a traducao. E o mesmo AuthService de
// producao — o bypass nao tem um caminho de sessao proprio.
type DevSessionAdapter struct {
	auth     *AuthService
	sessions repository.SessionRepository
	now      func() time.Time
}

func NewDevSessionAdapter(auth *AuthService, sessions repository.SessionRepository, now func() time.Time) *DevSessionAdapter {
	if now == nil {
		now = time.Now
	}
	return &DevSessionAdapter{auth: auth, sessions: sessions, now: now}
}

// UserIDByEmail acha o usuario ativo pelo e-mail normalizado.
func (a *DevSessionAdapter) UserIDByEmail(ctx context.Context, email string) (uuid.UUID, error) {
	user, err := a.auth.users.FindByEmail(ctx, NormalizeEmail(email))
	if err != nil {
		return uuid.Nil, err
	}
	return user.ID, nil
}

// StartSession cria uma sessao real, pelo mesmo caminho do login.
func (a *DevSessionAdapter) StartSession(
	ctx context.Context, userID uuid.UUID, ip, userAgent string,
) (string, time.Time, error) {
	grant, err := a.auth.StartSession(ctx, userID, ip, userAgent)
	if err != nil {
		return "", time.Time{}, err
	}
	return grant.Token, grant.ExpiresAt, nil
}

// SessionValid diz se o token ainda resolve para uma sessao valida.
//
// O bypass usa isto para nao atropelar uma sessao real — e para nao travar o dev em
// 401 quando o cookie ficou velho.
func (a *DevSessionAdapter) SessionValid(ctx context.Context, token string) bool {
	session, user, err := a.sessions.FindByTokenHashWithUser(ctx, crypto.HashToken(token))
	if err != nil {
		return false
	}
	return session.IsValidAt(a.now()) && user.CanAuthenticate()
}
