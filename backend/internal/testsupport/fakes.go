// Package testsupport tem dublês in-memory dos repositories, usados pelos testes
// de service e de handler.
//
// Os testes de integracao (F9) rodam contra o Postgres de verdade. Estes dublês
// existem para os testes de unidade exercitarem regra de negocio sem banco — nao
// para substituir aquela cobertura.
package testsupport

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

// UserRepo e um UserRepository in-memory.
type UserRepo struct {
	mu    sync.Mutex
	byID  map[uuid.UUID]*entity.User
	Calls struct {
		FindByEmail        int
		UpdatePasswordHash int
	}
	// FailCreate, quando setado, faz Create devolver este erro.
	FailCreate error
}

func NewUserRepo() *UserRepo {
	return &UserRepo{byID: make(map[uuid.UUID]*entity.User)}
}

func (r *UserRepo) Create(_ context.Context, u *entity.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.FailCreate != nil {
		return r.FailCreate
	}
	for _, existing := range r.byID {
		if existing.Email == u.Email && existing.DeletedAt == nil {
			return derr.Conflict("e-mail ja cadastrado",
				derr.Detail{Field: "email", Code: "duplicated"})
		}
	}
	clone := *u
	r.byID[u.ID] = &clone
	return nil
}

func (r *UserRepo) FindByEmail(_ context.Context, email string) (*entity.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Calls.FindByEmail++
	for _, u := range r.byID {
		if u.Email == email && u.DeletedAt == nil {
			clone := *u
			return &clone, nil
		}
	}
	return nil, derr.NotFound("usuario nao encontrado")
}

func (r *UserRepo) FindByID(_ context.Context, id uuid.UUID) (*entity.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u, ok := r.byID[id]; ok && u.DeletedAt == nil {
		clone := *u
		return &clone, nil
	}
	return nil, derr.NotFound("usuario nao encontrado")
}

func (r *UserRepo) UpdatePasswordHash(_ context.Context, id uuid.UUID, hash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Calls.UpdatePasswordHash++
	u, ok := r.byID[id]
	if !ok {
		return derr.NotFound("usuario nao encontrado")
	}
	u.PasswordHash = hash
	return nil
}

func (r *UserRepo) TouchLastLogin(_ context.Context, id uuid.UUID, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u, ok := r.byID[id]; ok {
		u.LastLoginAt = &at
	}
	return nil
}

func (r *UserRepo) List(_ context.Context) ([]entity.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]entity.User, 0, len(r.byID))
	for _, u := range r.byID {
		if u.DeletedAt == nil {
			out = append(out, *u)
		}
	}
	// Mais novos primeiro, como o repository de verdade.
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (r *UserRepo) UpdateAdminFields(_ context.Context, id uuid.UUID, in repository.AdminFields) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	u, ok := r.byID[id]
	if !ok || u.DeletedAt != nil {
		return derr.NotFound("usuario nao encontrado")
	}
	if in.Role != nil {
		u.Role = authz.Role(*in.Role)
	}
	if in.ScopeAllStores != nil {
		u.ScopeAllStores = *in.ScopeAllStores
	}
	if in.Status != nil {
		u.Status = *in.Status
	}
	u.UpdatedAt = u.UpdatedAt.Add(time.Second)
	return nil
}

// Put insere um usuario direto, para montar o cenario do teste.
func (r *UserRepo) Put(u entity.User) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[u.ID] = &u
}

// Get devolve o usuario como esta guardado agora.
func (r *UserRepo) Get(id uuid.UUID) (entity.User, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.byID[id]
	if !ok {
		return entity.User{}, false
	}
	return *u, true
}

// SessionRepo e um SessionRepository in-memory.
type SessionRepo struct {
	mu        sync.Mutex
	byID      map[uuid.UUID]*entity.Session
	users     *UserRepo
	SlideHits int
}

func NewSessionRepo(users *UserRepo) *SessionRepo {
	return &SessionRepo{byID: make(map[uuid.UUID]*entity.Session), users: users}
}

func (r *SessionRepo) Create(_ context.Context, s *entity.Session) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	clone := *s
	r.byID[s.ID] = &clone
	return nil
}

func (r *SessionRepo) FindByTokenHashWithUser(
	ctx context.Context, tokenHash string,
) (*entity.Session, *entity.User, error) {
	r.mu.Lock()
	var found *entity.Session
	for _, s := range r.byID {
		if s.TokenHash == tokenHash {
			clone := *s
			found = &clone
			break
		}
	}
	r.mu.Unlock()

	if found == nil {
		return nil, nil, derr.NotFound("sessao nao encontrada")
	}
	user, err := r.users.FindByID(ctx, found.UserID)
	if err != nil {
		// O join real nao filtra deleted_at; o middleware e que decide.
		user, err = r.userIgnoringDeleted(found.UserID)
		if err != nil {
			return nil, nil, err
		}
	}
	return found, user, nil
}

func (r *SessionRepo) userIgnoringDeleted(id uuid.UUID) (*entity.User, error) {
	r.users.mu.Lock()
	defer r.users.mu.Unlock()
	if u, ok := r.users.byID[id]; ok {
		clone := *u
		return &clone, nil
	}
	return nil, derr.NotFound("usuario nao encontrado")
}

func (r *SessionRepo) Slide(_ context.Context, id uuid.UUID, expiresAt, lastUsedAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.SlideHits++
	if s, ok := r.byID[id]; ok {
		s.ExpiresAt = expiresAt
		s.LastUsedAt = &lastUsedAt
	}
	return nil
}

func (r *SessionRepo) DeleteByTokenHash(_ context.Context, tokenHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, s := range r.byID {
		if s.TokenHash == tokenHash {
			delete(r.byID, id)
		}
	}
	return nil
}

func (r *SessionRepo) DeleteByID(_ context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.byID, id)
	return nil
}

func (r *SessionRepo) DeleteAllForUserExcept(_ context.Context, userID, keep uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, s := range r.byID {
		if s.UserID == userID && id != keep {
			delete(r.byID, id)
		}
	}
	return nil
}

// Count devolve quantas sessoes existem.
func (r *SessionRepo) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.byID)
}

// CountForUser devolve quantas sessoes o usuario tem.
func (r *SessionRepo) CountForUser(userID uuid.UUID) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, s := range r.byID {
		if s.UserID == userID {
			n++
		}
	}
	return n
}

// Put insere uma sessao direto, para montar o cenario do teste.
func (r *SessionRepo) Put(s entity.Session) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[s.ID] = &s
}

// UserStoreRepo e um UserStoreRepository in-memory.
type UserStoreRepo struct {
	mu sync.Mutex
	// byUser guarda o vinculo usuario -> lojas.
	byUser map[uuid.UUID][]uuid.UUID
	// Stores sao as lojas que "existem", para ExistingStoreIDs.
	Stores map[uuid.UUID]struct{}
	// FailStoreIDsFor, quando setado, faz StoreIDsFor devolver este erro.
	FailStoreIDsFor error
}

func NewUserStoreRepo() *UserStoreRepo {
	return &UserStoreRepo{
		byUser: make(map[uuid.UUID][]uuid.UUID),
		Stores: make(map[uuid.UUID]struct{}),
	}
}

func (r *UserStoreRepo) StoreIDsFor(_ context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.FailStoreIDsFor != nil {
		return nil, r.FailStoreIDsFor
	}
	return append([]uuid.UUID(nil), r.byUser[userID]...), nil
}

func (r *UserStoreRepo) Replace(_ context.Context, userID uuid.UUID, storeIDs []uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(storeIDs) == 0 {
		delete(r.byUser, userID)
		return nil
	}
	r.byUser[userID] = append([]uuid.UUID(nil), storeIDs...)
	return nil
}

func (r *UserStoreRepo) ExistingStoreIDs(_ context.Context, storeIDs []uuid.UUID) ([]uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var found []uuid.UUID
	for _, id := range storeIDs {
		if _, ok := r.Stores[id]; ok {
			found = append(found, id)
		}
	}
	return found, nil
}

// AddStore registra uma loja como existente e devolve o id.
func (r *UserStoreRepo) AddStore() uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := uuid.New()
	r.Stores[id] = struct{}{}
	return id
}

// Compile-time: os dublês precisam satisfazer as interfaces de verdade.
var (
	_ repository.UserRepository      = (*UserRepo)(nil)
	_ repository.SessionRepository   = (*SessionRepo)(nil)
	_ repository.UserStoreRepository = (*UserStoreRepo)(nil)
	_ repository.FileRepository      = (*FileRepo)(nil)

	_ repository.ResourceRepository[entity.Planogram] = (*ResourceRepo[entity.Planogram])(nil)
)

// FileRepo e um FileRepository in-memory.
type FileRepo struct {
	mu   sync.Mutex
	byID map[uuid.UUID]*entity.File
	// FailCreate, quando setado, faz Create devolver este erro. Serve para testar a
	// limpeza do arquivo orfao.
	FailCreate error
}

func NewFileRepo() *FileRepo {
	return &FileRepo{byID: make(map[uuid.UUID]*entity.File)}
}

func (r *FileRepo) Create(_ context.Context, f *entity.File) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.FailCreate != nil {
		return r.FailCreate
	}
	clone := *f
	r.byID[f.ID] = &clone
	return nil
}

func (r *FileRepo) Get(_ context.Context, id uuid.UUID) (*entity.File, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if f, ok := r.byID[id]; ok && f.DeletedAt == nil {
		clone := *f
		return &clone, nil
	}
	return nil, derr.NotFound("arquivo nao encontrado")
}

func (r *FileRepo) SoftDelete(_ context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.byID[id]
	if !ok || f.DeletedAt != nil {
		return derr.NotFound("arquivo nao encontrado")
	}
	now := time.Now()
	f.DeletedAt = &now
	return nil
}

// Live devolve os arquivos nao apagados.
func (r *FileRepo) Live() []entity.File {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]entity.File, 0, len(r.byID))
	for _, f := range r.byID {
		if f.DeletedAt == nil {
			out = append(out, *f)
		}
	}
	return out
}

// ResourceRepo e um ResourceRepository in-memory, o minimo para os testes de
// handler exercitarem a pilha HTTP sem Postgres.
//
// A logica de listagem (order, q, filtros, escopo) **nao** e reimplementada aqui: ela
// e verificada pelo SQL gerado em repository/postgres e pela validacao por curl. Um
// dublê que refizesse a query estaria testando o dublê.
type ResourceRepo[T any] struct {
	mu   sync.Mutex
	byID map[uuid.UUID]*T
	// InScope controla o ExistsInScope. Vazio = aceita qualquer id.
	InScope map[uuid.UUID]struct{}
	// Spec e usado para saber se e hard delete.
	Spec entity.Spec
	// LastChanges guarda o ultimo Create/Update, para o teste inspecionar.
	LastChanges entity.Changes
	// Hydrate monta a entidade a partir das mudancas, quando o teste precisa que o
	// resultado reflita o que foi gravado.
	Hydrate func(id uuid.UUID, changes entity.Changes) T
}

func NewResourceRepo[T any](spec entity.Spec) *ResourceRepo[T] {
	return &ResourceRepo[T]{byID: make(map[uuid.UUID]*T), Spec: spec}
}

func (r *ResourceRepo[T]) List(_ context.Context, _ authz.Actor, _ entity.ListQuery) ([]T, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]T, 0, len(r.byID))
	for _, v := range r.byID {
		out = append(out, *v)
	}
	return out, nil
}

func (r *ResourceRepo[T]) Get(_ context.Context, _ authz.Actor, id uuid.UUID) (*T, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if v, ok := r.byID[id]; ok {
		clone := *v
		return &clone, nil
	}
	return nil, derr.NotFound(r.Spec.NotFound)
}

func (r *ResourceRepo[T]) Create(_ context.Context, _ authz.Actor, changes entity.Changes) (*T, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.LastChanges = changes

	id := uuid.New()
	var v T
	if r.Hydrate != nil {
		v = r.Hydrate(id, changes)
	}
	r.byID[id] = &v
	clone := v
	return &clone, nil
}

func (r *ResourceRepo[T]) Update(
	_ context.Context, _ authz.Actor, id uuid.UUID, changes entity.Changes,
) (*T, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.LastChanges = changes

	if _, ok := r.byID[id]; !ok {
		return nil, derr.NotFound(r.Spec.NotFound)
	}
	if r.Hydrate != nil {
		v := r.Hydrate(id, changes)
		r.byID[id] = &v
	}
	clone := *r.byID[id]
	return &clone, nil
}

func (r *ResourceRepo[T]) Delete(_ context.Context, _ authz.Actor, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byID[id]; !ok {
		return derr.NotFound(r.Spec.NotFound)
	}
	delete(r.byID, id)
	return nil
}

func (r *ResourceRepo[T]) ExistsInScope(_ context.Context, _ authz.Actor, id uuid.UUID) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.InScope) == 0 {
		return true, nil
	}
	_, ok := r.InScope[id]
	return ok, nil
}

// Allow registra um id como existente e dentro do escopo.
func (r *ResourceRepo[T]) Allow(id uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.InScope == nil {
		r.InScope = map[uuid.UUID]struct{}{}
	}
	r.InScope[id] = struct{}{}
}

// Count devolve quantos registros existem.
func (r *ResourceRepo[T]) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.byID)
}

// IDs devolve os ids gravados.
func (r *ResourceRepo[T]) IDs() []uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]uuid.UUID, 0, len(r.byID))
	for id := range r.byID {
		out = append(out, id)
	}
	return out
}
