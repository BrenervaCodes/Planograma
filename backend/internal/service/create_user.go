package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

// CreateUserInput e a entrada completa de criacao de usuario.
type CreateUserInput struct {
	Name     string
	Email    string
	Password string
	Role     authz.Role

	ScopeAllStores bool

	// CreatedBy e nil no auto-registro: quem se cadastra sozinho nao tem criador.
	CreatedBy *uuid.UUID
}

// userFactory e o **unico** caminho de criacao de usuario.
//
// Os dois caminhos que criam usuario — auto-registro (`AuthService.Register`) e
// criacao por admin (`UserService.Create`) — passam por aqui. Duplicar a criacao
// e como o hashing e a normalizacao de e-mail divergem entre os dois, e o bug
// aparece meses depois so em um deles.
type userFactory struct {
	users  repository.UserRepository
	hasher *crypto.Hasher
	now    func() time.Time
}

func newUserFactory(users repository.UserRepository, hasher *crypto.Hasher, now func() time.Time) *userFactory {
	if now == nil {
		now = time.Now
	}
	return &userFactory{users: users, hasher: hasher, now: now}
}

// create valida, normaliza, gera o hash e persiste.
func (f *userFactory) create(ctx context.Context, in CreateUserInput) (*entity.User, error) {
	name := strings.TrimSpace(in.Name)
	email := NormalizeEmail(in.Email)

	var details []derr.Detail
	details = appendIf(details, validateName(name))
	details = appendIf(details, validateEmail(email))
	details = appendIf(details, validatePassword(in.Password, "password"))
	if !in.Role.Valid() {
		// Role fora da lista e erro explicito, nunca default silencioso: cair em
		// viewer esconderia um typo, e cair em admin seria escalonamento.
		details = append(details, derr.Detail{
			Field: "role", Code: "invalid",
			Message: "precisa ser admin, editor ou viewer",
		})
	}
	if len(details) > 0 {
		return nil, derr.Validation("dados de usuario invalidos", details...)
	}

	// Checagem antecipada para devolver 409 com mensagem clara. A constraint do
	// banco continua sendo a garantia real: duas requisicoes simultaneas com o
	// mesmo e-mail passam as duas por aqui.
	if _, err := f.users.FindByEmail(ctx, email); err == nil {
		return nil, derr.Conflict("e-mail ja cadastrado",
			derr.Detail{Field: "email", Code: "duplicated"})
	} else if !errors.Is(err, derr.ErrNotFound) {
		return nil, err
	}

	hash, err := f.hasher.Hash(in.Password)
	if err != nil {
		return nil, derr.Internal("gerar hash de senha", err)
	}

	now := f.now()
	user := &entity.User{
		ID:             uuid.New(),
		Name:           name,
		Email:          email,
		PasswordHash:   hash,
		Role:           in.Role,
		ScopeAllStores: in.ScopeAllStores,
		Status:         entity.UserStatusActive,
		CreatedBy:      in.CreatedBy,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := f.users.Create(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}
