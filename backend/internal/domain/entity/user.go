package entity

import (
	"time"

	"github.com/google/uuid"

	"planograma/backend/internal/domain/authz"
)

// Status possiveis de um usuario. Espelham o CHECK chk_users_status.
const (
	UserStatusActive   = "active"
	UserStatusDisabled = "disabled"
)

// User e o usuario da plataforma.
//
// PasswordHash tem tag `json:"-"`: mesmo que alguem serialize a entidade por
// engano em vez do DTO, o hash nao sai na resposta.
type User struct {
	ID             uuid.UUID  `gorm:"column:id;primaryKey"`
	Name           string     `gorm:"column:name"`
	Email          string     `gorm:"column:email"`
	PasswordHash   string     `gorm:"column:password_hash" json:"-"`
	Role           authz.Role `gorm:"column:role"`
	ScopeAllStores bool       `gorm:"column:scope_all_stores"`
	Status         string     `gorm:"column:status"`
	LastLoginAt    *time.Time `gorm:"column:last_login_at"`

	// CreatedBy e nil para quem se auto-registrou e para o usuario do seed:
	// eles nao tem criador.
	CreatedBy *uuid.UUID `gorm:"column:created_by"`

	CreatedAt time.Time  `gorm:"column:created_at"`
	UpdatedAt time.Time  `gorm:"column:updated_at"`
	DeletedAt *time.Time `gorm:"column:deleted_at"`
}

// TableName fixa o nome da tabela sem depender da pluralizacao do GORM.
func (User) TableName() string { return "users" }

// CanAuthenticate diz se este usuario pode abrir sessao. Usuario desativado ou
// apagado nao pode — e o login responde o mesmo 401 generico nos dois casos,
// para nao revelar o estado da conta.
func (u User) CanAuthenticate() bool {
	return u.Status == UserStatusActive && u.DeletedAt == nil
}

// Actor converte o usuario no ator usado pelo resto da aplicacao.
func (u User) Actor() authz.Actor {
	return authz.Actor{
		UserID:         u.ID,
		Name:           u.Name,
		Email:          u.Email,
		Role:           u.Role,
		ScopeAllStores: u.ScopeAllStores,
		CreatedAt:      u.CreatedAt,
	}
}
