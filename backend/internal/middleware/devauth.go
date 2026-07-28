package middleware

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Contrato do bypass de sessao para desenvolvimento (DEV_AUTO_LOGIN).
//
// Este arquivo **nao** tem build tag: e o que permite `cmd/api` compilar igual nos
// dois modos. A implementacao e que e trocada — `devauth_on.go` (com `-tags dev`) e
// `devauth_off.go` (sem a tag, um no-op).

// HeaderDevAutoLogin marca a resposta em que o bypass disparou.
const HeaderDevAutoLogin = "X-Dev-Auto-Login"

// DevOptOutCookie e gravado pelo logout. Sem ele o bypass recriaria a sessao na
// hora e a tela de login nunca apareceria.
const DevOptOutCookie = "dev_no_auto_login"

// devOptOutTTL e por quanto tempo o logout suspende o bypass.
const devOptOutTTL = time.Hour

// DevSessionStarter e o minimo que o bypass precisa do resto da aplicacao.
//
// So tipos primitivos: assim o middleware nao importa `service`, e a mesma
// interface serve aos dois builds.
type DevSessionStarter interface {
	// UserIDByEmail acha o usuario ativo pelo e-mail. Erro quando nao existe.
	UserIDByEmail(ctx context.Context, email string) (uuid.UUID, error)

	// StartSession cria uma sessao **real** (linha em `sessions`) e devolve o token
	// em claro.
	StartSession(ctx context.Context, userID uuid.UUID, ip, userAgent string) (token string, expiresAt time.Time, err error)

	// SessionValid diz se o token apresentado ainda resolve para uma sessao valida.
	SessionValid(ctx context.Context, token string) bool
}

// DevAutoLoginOptions sao os parametros do bypass.
type DevAutoLoginOptions struct {
	// Email e o usuario que o bypass assume. Vazio = desligado.
	Email        string
	CookieSecure bool
	Now          func() time.Time
}
