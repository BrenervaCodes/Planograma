package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/rs/zerolog"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

// UserService cuida da gestao de usuarios por um admin.
type UserService struct {
	users      repository.UserRepository
	userStores repository.UserStoreRepository
	// factory e o mesmo caminho de criacao que o AuthService.Register usa.
	factory *userFactory
	log     zerolog.Logger
}

func NewUserService(
	users repository.UserRepository,
	userStores repository.UserStoreRepository,
	hasher *crypto.Hasher,
	log zerolog.Logger,
) *UserService {
	return &UserService{
		users:      users,
		userStores: userStores,
		factory:    newUserFactory(users, hasher, nil),
		log:        log,
	}
}

// CreateInput e a entrada de POST /api/users.
type CreateInput struct {
	Name     string
	Email    string
	Password string
	// Role vem como string do JSON e e validada no caminho de criacao — role
	// desconhecida da 400, nunca default silencioso.
	Role string

	ScopeAllStores bool
	StoreIDs       *[]uuid.UUID
}

// Create cria um usuario com a role definida pelo admin.
//
// Um admin pode criar outro admin. A trava de nao rebaixar a si mesmo
// (UpdateAdmin) continua valendo e e suficiente para nunca ficar sem admin.
func (s *UserService) Create(
	ctx context.Context, actor authz.Actor, in CreateInput,
) (*entity.User, []uuid.UUID, error) {
	// Valida store_ids **antes** de criar: senao um store_ids ruim deixaria um
	// usuario criado no banco e a requisicao respondendo erro.
	if err := s.validateStoreIDs(ctx, in.ScopeAllStores, in.StoreIDs); err != nil {
		return nil, nil, err
	}

	user, err := s.factory.create(ctx, CreateUserInput{
		Name:           in.Name,
		Email:          in.Email,
		Password:       in.Password,
		Role:           authz.Role(in.Role),
		ScopeAllStores: in.ScopeAllStores,
		CreatedBy:      &actor.UserID,
	})
	if err != nil {
		return nil, nil, err
	}

	if err := s.applyStoreIDs(ctx, user.ID, in.ScopeAllStores, in.StoreIDs); err != nil {
		return nil, nil, err
	}
	storeIDs, err := s.userStores.StoreIDsFor(ctx, user.ID)
	if err != nil {
		return nil, nil, err
	}

	s.log.Info().
		Str("actor_id", actor.UserID.String()).
		Str("created_id", user.ID.String()).
		Str("role", string(user.Role)).
		Bool("scope_all_stores", user.ScopeAllStores).
		Int("store_count", len(storeIDs)).
		Msg("usuario criado por admin")

	return user, storeIDs, nil
}

// AdminUpdateInput sao as alteracoes pedidas. Ponteiro nil = campo ausente no
// PATCH, ou seja, nao mexe.
type AdminUpdateInput struct {
	Role           *string
	ScopeAllStores *bool
	Status         *string
	StoreIDs       *[]uuid.UUID
}

// SetRole troca a role de um usuario identificado por e-mail.
//
// Nao tem a trava de auto-rebaixamento do UpdateAdmin de proposito: quem chama
// isto e o CLI, que roda com acesso ao shell e a DSN do banco. Uma trava ali seria
// teatro — e o CLI e justamente a saida de emergencia para quando a instalacao
// ficou sem admin.
func (s *UserService) SetRole(ctx context.Context, rawEmail string, role authz.Role) (*entity.User, error) {
	if !role.Valid() {
		return nil, derr.Validation("role invalida",
			derr.Detail{Field: "role", Code: "invalid", Message: "use admin, editor ou viewer"})
	}

	user, err := s.users.FindByEmail(ctx, NormalizeEmail(rawEmail))
	if err != nil {
		return nil, err
	}

	roleStr := string(role)
	if err := s.users.UpdateAdminFields(ctx, user.ID, repository.AdminFields{Role: &roleStr}); err != nil {
		return nil, err
	}
	return s.users.FindByID(ctx, user.ID)
}

// List devolve todos os usuarios nao apagados.
func (s *UserService) List(ctx context.Context) ([]entity.User, error) {
	return s.users.List(ctx)
}

// StoreIDsFor devolve as lojas de um usuario.
func (s *UserService) StoreIDsFor(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	return s.userStores.StoreIDsFor(ctx, userID)
}

// UpdateAdmin altera role, escopo, status e lojas de um usuario.
//
// A unica trava e o ator nao poder se rebaixar nem se desativar. Ela e suficiente
// para a instalacao nunca ficar sem admin: quem esta mexendo *e* um admin, e ele
// nao consegue remover a si mesmo. Um admin pode mexer em outro admin — se dois
// admins quiserem se rebaixar mutuamente, isso e decisao deles, nao acidente.
func (s *UserService) UpdateAdmin(
	ctx context.Context, actor authz.Actor, targetID uuid.UUID, in AdminUpdateInput,
) (*entity.User, []uuid.UUID, error) {
	target, err := s.users.FindByID(ctx, targetID)
	if err != nil {
		return nil, nil, err
	}

	// Estado resultante depois de aplicar o patch, que e o que precisa ser
	// validado — nao os campos isolados.
	role := string(target.Role)
	if in.Role != nil {
		role = *in.Role
	}
	status := target.Status
	if in.Status != nil {
		status = *in.Status
	}
	scopeAll := target.ScopeAllStores
	if in.ScopeAllStores != nil {
		scopeAll = *in.ScopeAllStores
	}

	var details []derr.Detail
	if !authz.Role(role).Valid() {
		details = append(details, derr.Detail{
			Field: "role", Code: "invalid",
			Message: "precisa ser admin, editor ou viewer",
		})
	}
	if status != entity.UserStatusActive && status != entity.UserStatusDisabled {
		details = append(details, derr.Detail{
			Field: "status", Code: "invalid",
			Message: "precisa ser active ou disabled",
		})
	}
	if len(details) > 0 {
		return nil, nil, derr.Validation("dados invalidos", details...)
	}

	if err := s.checkSelfLock(actor, targetID, role, status); err != nil {
		return nil, nil, err
	}

	if err := s.validateStoreIDs(ctx, scopeAll, in.StoreIDs); err != nil {
		return nil, nil, err
	}

	if err := s.users.UpdateAdminFields(ctx, targetID, repository.AdminFields{
		Role:           in.Role,
		ScopeAllStores: in.ScopeAllStores,
		Status:         in.Status,
	}); err != nil {
		return nil, nil, err
	}

	if err := s.applyStoreIDs(ctx, targetID, scopeAll, in.StoreIDs); err != nil {
		return nil, nil, err
	}

	updated, err := s.users.FindByID(ctx, targetID)
	if err != nil {
		return nil, nil, err
	}
	storeIDs, err := s.userStores.StoreIDsFor(ctx, targetID)
	if err != nil {
		return nil, nil, err
	}

	s.log.Info().
		Str("actor_id", actor.UserID.String()).
		Str("target_id", targetID.String()).
		Str("role", string(updated.Role)).
		Str("status", updated.Status).
		Bool("scope_all_stores", updated.ScopeAllStores).
		Int("store_count", len(storeIDs)).
		Msg("usuario atualizado por admin")

	return updated, storeIDs, nil
}

// checkSelfLock impede o ator de tirar o proprio acesso.
func (s *UserService) checkSelfLock(actor authz.Actor, targetID uuid.UUID, role, status string) error {
	if actor.UserID != targetID {
		return nil
	}
	if role != string(authz.RoleAdmin) {
		return derr.Unprocessable("um admin nao pode rebaixar a propria role",
			derr.Detail{Field: "role", Code: "self_demotion"})
	}
	if status != entity.UserStatusActive {
		return derr.Unprocessable("um admin nao pode se desativar",
			derr.Detail{Field: "status", Code: "self_deactivation"})
	}
	return nil
}

// validateStoreIDs recusa lojas com escopo total e exige que cada id exista.
func (s *UserService) validateStoreIDs(ctx context.Context, scopeAll bool, storeIDs *[]uuid.UUID) error {
	if storeIDs == nil {
		return nil
	}
	if scopeAll && len(*storeIDs) > 0 {
		return derr.Unprocessable(
			"store_ids so vale com scope_all_stores = false",
			derr.Detail{Field: "store_ids", Code: "not_applicable"})
	}
	if len(*storeIDs) == 0 {
		return nil
	}

	found, err := s.userStores.ExistingStoreIDs(ctx, *storeIDs)
	if err != nil {
		return err
	}

	existing := make(map[uuid.UUID]struct{}, len(found))
	for _, id := range found {
		existing[id] = struct{}{}
	}

	var details []derr.Detail
	for _, id := range *storeIDs {
		if _, ok := existing[id]; !ok {
			details = append(details, derr.Detail{
				Field: "store_ids", Code: "not_found", Message: id.String(),
			})
		}
	}
	if len(details) > 0 {
		return derr.Unprocessable("loja inexistente em store_ids", details...)
	}
	return nil
}

// applyStoreIDs grava o vinculo com as lojas.
//
// Quando o escopo passa a ser total, os vinculos sao **apagados**. Guardar os
// antigos faria um futuro `scope_all_stores = false` restaurar em silencio um
// acesso que ninguem pediu de novo; melhor o usuario voltar sem loja nenhuma e o
// admin declarar o escopo outra vez.
func (s *UserService) applyStoreIDs(
	ctx context.Context, targetID uuid.UUID, scopeAll bool, storeIDs *[]uuid.UUID,
) error {
	switch {
	case scopeAll:
		if err := s.userStores.Replace(ctx, targetID, nil); err != nil {
			return fmt.Errorf("limpar escopo por loja: %w", err)
		}
	case storeIDs != nil:
		if err := s.userStores.Replace(ctx, targetID, *storeIDs); err != nil {
			return err
		}
	}
	return nil
}
