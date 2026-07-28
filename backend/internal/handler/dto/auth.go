// Package dto tem as formas de entrada e saida da API.
//
// Os nomes de campo sao snake_case e os timestamps saem como `created_date` /
// `updated_date`, exatamente como as telas ja consomem hoje.
package dto

import (
	"time"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/entity"
)

// RegisterRequest e o corpo de POST /api/auth/register.
type RegisterRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginRequest e o corpo de POST /api/auth/login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// ChangePasswordRequest e o corpo de POST /api/auth/change-password.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// User e a representacao publica do usuario.
//
// Nao existe campo de senha nesta struct — nem com tag `json:"-"`. A garantia de
// que o hash nao vaza vem de a resposta ser montada a partir daqui, e nao da
// entidade.
type User struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Email          string `json:"email"`
	Role           string `json:"role"`
	ScopeAllStores bool   `json:"scope_all_stores"`
	CreatedDate    string `json:"created_date"`
}

// UserFromEntity monta o DTO a partir da entidade.
func UserFromEntity(u *entity.User) User {
	return User{
		ID:             u.ID.String(),
		Name:           u.Name,
		Email:          u.Email,
		Role:           string(u.Role),
		ScopeAllStores: u.ScopeAllStores,
		CreatedDate:    u.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// UserFromActor monta o DTO a partir do ator da sessao, sem uma segunda query.
func UserFromActor(a authz.Actor) User {
	return User{
		ID:             a.UserID.String(),
		Name:           a.Name,
		Email:          a.Email,
		Role:           string(a.Role),
		ScopeAllStores: a.ScopeAllStores,
		CreatedDate:    a.CreatedAt.UTC().Format(time.RFC3339),
	}
}
