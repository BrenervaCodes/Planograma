package authz_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/authz"
)

// A matriz inteira, explicita. Escrita a mao de proposito: se alguem mexer em
// rolePerms, este teste mostra exatamente qual celula mudou — o que uma
// verificacao esperta derivada da propria implementacao nao faria.
func TestCan_MatrizCompleta(t *testing.T) {
	esperado := map[authz.Role]map[authz.Perm]bool{
		authz.RoleAdmin: {
			authz.StoreRead: true, authz.StoreWrite: true,
			authz.EquipRead: true, authz.EquipWrite: true,
			authz.ProductRead: true, authz.ProductWrite: true,
			authz.PlanoRead: true, authz.PlanoWrite: true,
			authz.FileWrite: true, authz.UserManage: true,
		},
		authz.RoleEditor: {
			authz.StoreRead: true, authz.StoreWrite: true,
			authz.EquipRead: true, authz.EquipWrite: true,
			authz.ProductRead: true, authz.ProductWrite: true,
			authz.PlanoRead: true, authz.PlanoWrite: true,
			authz.FileWrite: true,
			// editor nao gerencia usuarios: quem decide quem tem acesso e admin.
			authz.UserManage: false,
		},
		authz.RoleViewer: {
			authz.StoreRead: true, authz.EquipRead: true,
			authz.ProductRead: true, authz.PlanoRead: true,
			authz.StoreWrite: false, authz.EquipWrite: false,
			authz.ProductWrite: false, authz.PlanoWrite: false,
			authz.FileWrite: false, authz.UserManage: false,
		},
	}

	for role, perms := range esperado {
		t.Run(string(role), func(t *testing.T) {
			// Toda permissao conhecida tem que estar declarada no esperado, senao
			// uma Perm nova passaria sem cobertura.
			require.Len(t, perms, len(authz.AllPerms),
				"a matriz esperada tem que cobrir todas as %d permissoes", len(authz.AllPerms))

			actor := authz.Actor{Role: role}
			for _, p := range authz.AllPerms {
				want, declared := perms[p]
				require.True(t, declared, "permissao %s nao declarada para %s", p, role)
				assert.Equal(t, want, actor.Can(p), "%s.Can(%s)", role, p)
			}
		})
	}
}

// Role desconhecida nao ganha nada. O default e negar — nunca cair em viewer nem
// em admin por acidente.
func TestCan_RoleDesconhecidaNegaTudo(t *testing.T) {
	for _, role := range []authz.Role{"", "superadmin", "Admin", "ADMIN", "root"} {
		actor := authz.Actor{Role: role}
		for _, p := range authz.AllPerms {
			assert.False(t, actor.Can(p), "role %q nao deveria poder %s", role, p)
		}
	}
}

func TestRole_Valid(t *testing.T) {
	validas := []authz.Role{authz.RoleAdmin, authz.RoleEditor, authz.RoleViewer}
	for _, r := range validas {
		assert.True(t, r.Valid(), "%s", r)
	}
	for _, r := range []authz.Role{"", "superadmin", "Admin", "viewers"} {
		assert.False(t, r.Valid(), "%q", r)
	}
}

func TestHasStoreAccess(t *testing.T) {
	lojaA, lojaB := uuid.New(), uuid.New()

	tests := []struct {
		name  string
		actor authz.Actor
		loja  uuid.UUID
		want  bool
	}{
		{
			"admin alcanca qualquer loja",
			authz.Actor{Role: authz.RoleAdmin, ScopeAllStores: false},
			lojaA, true,
		},
		{
			"escopo total alcanca qualquer loja",
			authz.Actor{Role: authz.RoleViewer, ScopeAllStores: true},
			lojaA, true,
		},
		{
			"escopo por loja alcanca a que tem",
			authz.Actor{Role: authz.RoleEditor, StoreIDs: []uuid.UUID{lojaA}},
			lojaA, true,
		},
		{
			"escopo por loja nao alcanca a de fora",
			authz.Actor{Role: authz.RoleEditor, StoreIDs: []uuid.UUID{lojaA}},
			lojaB, false,
		},
		{
			"sem loja nenhuma nao alcanca nada",
			authz.Actor{Role: authz.RoleEditor, StoreIDs: nil},
			lojaA, false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.actor.HasStoreAccess(tt.loja))
		})
	}
}

// PermsOf devolve copia: mexer no resultado nao pode alterar a matriz real.
func TestPermsOf_DevolveCopia(t *testing.T) {
	perms := authz.PermsOf(authz.RoleViewer)
	require.False(t, perms[authz.StoreWrite])

	perms[authz.StoreWrite] = true

	assert.False(t, authz.Actor{Role: authz.RoleViewer}.Can(authz.StoreWrite),
		"a matriz real nao pode ser mutavel de fora")
}
