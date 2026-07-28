package dto

import (
	"time"

	"github.com/google/uuid"

	"planograma/backend/internal/domain/entity"
)

// AdminUser e a visao de um usuario para quem tem user:manage. Tem mais campos
// que dto.User (status, store_ids) porque a rota e restrita a admin.
//
// Continua sem campo de senha: nem aqui nem em dto.User existe onde o
// password_hash caberia.
type AdminUser struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Email          string   `json:"email"`
	Role           string   `json:"role"`
	ScopeAllStores bool     `json:"scope_all_stores"`
	Status         string   `json:"status"`
	StoreIDs       []string `json:"store_ids"`
	CreatedDate    string   `json:"created_date"`
	UpdatedDate    string   `json:"updated_date"`
}

// CreateUserRequest e o corpo de POST /api/users.
//
// Role e obrigatoria e vem como string: role desconhecida responde 400, nunca cai
// em default silencioso.
type CreateUserRequest struct {
	Name           string    `json:"name"`
	Email          string    `json:"email"`
	Password       string    `json:"password"`
	Role           string    `json:"role"`
	ScopeAllStores bool      `json:"scope_all_stores"`
	StoreIDs       *[]string `json:"store_ids"`
}

// PatchUserRequest e o corpo de PATCH /api/users/{id}.
//
// Ponteiro nil = chave ausente no JSON, ou seja, nao mexe no campo. E o que da
// semantica de PATCH parcial sem confundir "ausente" com "zero".
type PatchUserRequest struct {
	Role           *string   `json:"role"`
	ScopeAllStores *bool     `json:"scope_all_stores"`
	Status         *string   `json:"status"`
	StoreIDs       *[]string `json:"store_ids"`
}

// AdminUserFrom monta o DTO. storeIDs pode ser nil na listagem, onde nao
// carregamos o vinculo de cada usuario para nao fazer uma query por linha.
func AdminUserFrom(u entity.User, storeIDs []uuid.UUID) AdminUser {
	out := AdminUser{
		ID:             u.ID.String(),
		Name:           u.Name,
		Email:          u.Email,
		Role:           string(u.Role),
		ScopeAllStores: u.ScopeAllStores,
		Status:         u.Status,
		StoreIDs:       []string{},
		CreatedDate:    u.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedDate:    u.UpdatedAt.UTC().Format(time.RFC3339),
	}
	for _, id := range storeIDs {
		out.StoreIDs = append(out.StoreIDs, id.String())
	}
	return out
}
