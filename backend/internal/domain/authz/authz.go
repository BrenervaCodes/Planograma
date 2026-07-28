// Package authz define quem e o ator de uma requisicao e o que ele pode fazer.
//
// Tudo em codigo, sem tabela: nao existem `roles`, `permissions` nem
// `role_permissions` no banco. Permissao e regra de aplicacao, e mantê-la em
// codigo faz a revisao dela ser code review em vez de arqueologia de dados.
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

// Perm e uma permissao pontual. Toda rota mutante declara a sua.
type Perm string

const (
	StoreRead    Perm = "store:read"
	StoreWrite   Perm = "store:write"
	EquipRead    Perm = "equipment:read"
	EquipWrite   Perm = "equipment:write"
	ProductRead  Perm = "product:read"
	ProductWrite Perm = "product:write"
	PlanoRead    Perm = "planogram:read"
	PlanoWrite   Perm = "planogram:write"
	FileWrite    Perm = "file:write"
	UserManage   Perm = "user:manage"
)

// AllPerms existe para o teste de cobertura conseguir varrer a matriz inteira.
var AllPerms = []Perm{
	StoreRead, StoreWrite,
	EquipRead, EquipWrite,
	ProductRead, ProductWrite,
	PlanoRead, PlanoWrite,
	FileWrite,
	UserManage,
}

// readPerms e writePerms sao os conjuntos de dominio, sem user:manage.
var (
	readPerms  = []Perm{StoreRead, EquipRead, ProductRead, PlanoRead}
	writePerms = []Perm{StoreWrite, EquipWrite, ProductWrite, PlanoWrite}
)

// rolePerms e a matriz de permissoes.
//
//   - admin:  tudo, incluindo gestao de usuarios
//   - editor: leitura e escrita de dominio, mais upload de arquivo. Nao gerencia
//     usuarios — quem edita quem tem acesso e admin.
//   - viewer: so leitura. E a role de quem se auto-registra.
var rolePerms = buildRolePerms()

func buildRolePerms() map[Role]map[Perm]bool {
	admin := make(map[Perm]bool, len(AllPerms))
	for _, p := range AllPerms {
		admin[p] = true
	}

	editor := make(map[Perm]bool, len(readPerms)+len(writePerms)+1)
	for _, p := range readPerms {
		editor[p] = true
	}
	for _, p := range writePerms {
		editor[p] = true
	}
	editor[FileWrite] = true

	viewer := make(map[Perm]bool, len(readPerms))
	for _, p := range readPerms {
		viewer[p] = true
	}

	return map[Role]map[Perm]bool{
		RoleAdmin:  admin,
		RoleEditor: editor,
		RoleViewer: viewer,
	}
}

// PermsOf devolve as permissoes de uma role. Existe para os testes; o codigo de
// producao pergunta por Actor.Can.
func PermsOf(r Role) map[Perm]bool {
	out := make(map[Perm]bool, len(rolePerms[r]))
	for p, ok := range rolePerms[r] {
		out[p] = ok
	}
	return out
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

// Can diz se o ator tem a permissao.
//
// Role desconhecida nao tem permissao nenhuma: o default e negar, nunca cair em
// viewer ou em admin por acidente.
func (a Actor) Can(p Perm) bool {
	perms, ok := rolePerms[a.Role]
	if !ok {
		return false
	}
	return perms[p]
}

// HasStoreAccess diz se o ator alcanca uma loja especifica.
//
// A filtragem de listagem acontece no banco (repository/postgres.ScopeStores);
// isto serve para checar um recurso pontual que ja foi carregado por outro
// caminho. Recurso fora do escopo responde 404, nunca 403 — um 403 confirmaria
// que o recurso existe.
func (a Actor) HasStoreAccess(storeID uuid.UUID) bool {
	if a.Role == RoleAdmin || a.ScopeAllStores {
		return true
	}
	for _, id := range a.StoreIDs {
		if id == storeID {
			return true
		}
	}
	return false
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
