// Package authz define quem e o ator de uma requisicao.
//
// Na F2 existe apenas a identidade (quem esta autenticado). As permissoes
// (Perm, rolePerms, Actor.Can) chegam na F3.
package authz

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Role e o papel do usuario. Sao fixas em codigo — nao existe tabela de roles.
type Role string

const (
	RoleAdmin  Role = "admin"
	RoleEditor Role = "editor"
	RoleViewer Role = "viewer"
)

// Valid diz se a role e uma das tres conhecidas. Vale para nao cair em default
// silencioso ao ler um valor de fora.
func (r Role) Valid() bool {
	switch r {
	case RoleAdmin, RoleEditor, RoleViewer:
		return true
	default:
		return false
	}
}

// Actor e o usuario autenticado da requisicao.
type Actor struct {
	UserID uuid.UUID
	Name   string
	Email  string
	Role   Role

	ScopeAllStores bool
	// StoreIDs so e carregado quando ScopeAllStores == false (F3).
	StoreIDs []uuid.UUID

	// CreatedAt existe para GET /api/auth/me montar a resposta sem uma segunda
	// query: o middleware de sessao ja carregou o usuario no mesmo join.
	CreatedAt time.Time
}

type ctxKeyActor struct{}

// WithActor injeta o ator no contexto. Feito pelo middleware de sessao.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, ctxKeyActor{}, a)
}

// ActorFrom devolve o ator da requisicao. ok == false em requisicao anonima.
func ActorFrom(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(ctxKeyActor{}).(Actor)
	return a, ok
}
