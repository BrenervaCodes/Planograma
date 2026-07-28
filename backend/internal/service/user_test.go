package service_test

import (
	"errors"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/service"
	"planograma/backend/internal/testsupport"
)

type userFixture struct {
	svc        *service.UserService
	hasher     *crypto.Hasher
	users      *testsupport.UserRepo
	userStores *testsupport.UserStoreRepo
}

func newUserFixture(t *testing.T) userFixture {
	t.Helper()

	hasher, err := crypto.NewHasher("pepper-de-teste-com-mais-de-32-bytes")
	require.NoError(t, err)

	users := testsupport.NewUserRepo()
	userStores := testsupport.NewUserStoreRepo()
	return userFixture{
		svc:        service.NewUserService(users, userStores, hasher, zerolog.New(io.Discard)),
		users:      users,
		userStores: userStores,
		hasher:     hasher,
	}
}

// putUser insere um usuario e devolve o ator equivalente.
func (f userFixture) putUser(role authz.Role, email string) (uuid.UUID, authz.Actor) {
	id := uuid.New()
	u := entity.User{
		ID: id, Name: "Usuario", Email: email,
		PasswordHash: "$argon2id$irrelevante", Role: role,
		ScopeAllStores: true, Status: entity.UserStatusActive,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	f.users.Put(u)
	return id, u.Actor()
}

func ptr[T any](v T) *T { return &v }

func TestUpdateAdmin_TrocaRole(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	alvo, _ := f.putUser(authz.RoleViewer, "viewer@example.com")

	updated, storeIDs, err := f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
		Role: ptr("editor"),
	})
	require.NoError(t, err)

	assert.Equal(t, authz.RoleEditor, updated.Role)
	assert.Empty(t, storeIDs)
}

func TestUpdateAdmin_TrocaStatus(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	alvo, _ := f.putUser(authz.RoleEditor, "editor@example.com")

	updated, _, err := f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
		Status: ptr(entity.UserStatusDisabled),
	})
	require.NoError(t, err)
	assert.Equal(t, entity.UserStatusDisabled, updated.Status)
}

func TestUpdateAdmin_CampoAusenteNaoMexe(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	alvo, _ := f.putUser(authz.RoleEditor, "editor@example.com")

	// PATCH so com status: a role tem que ficar como estava.
	updated, _, err := f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
		Status: ptr(entity.UserStatusDisabled),
	})
	require.NoError(t, err)

	assert.Equal(t, authz.RoleEditor, updated.Role, "role ausente no patch nao pode mudar")
	assert.True(t, updated.ScopeAllStores, "scope ausente no patch nao pode mudar")
}

// A trava que garante que a instalacao nunca fica sem admin.
func TestUpdateAdmin_NaoRebaixaASiMesmo(t *testing.T) {
	f := newUserFixture(t)
	adminID, admin := f.putUser(authz.RoleAdmin, "admin@example.com")

	for _, role := range []string{"editor", "viewer"} {
		t.Run("para "+role, func(t *testing.T) {
			_, _, err := f.svc.UpdateAdmin(t.Context(), admin, adminID, service.AdminUpdateInput{
				Role: ptr(role),
			})
			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrUnprocessable))

			var de *derr.Error
			require.True(t, errors.As(err, &de))
			require.NotEmpty(t, de.Details)
			assert.Equal(t, "self_demotion", de.Details[0].Code)

			// Nada mudou.
			stored, ok := f.users.Get(adminID)
			require.True(t, ok)
			assert.Equal(t, authz.RoleAdmin, stored.Role)
		})
	}
}

func TestUpdateAdmin_NaoSeDesativa(t *testing.T) {
	f := newUserFixture(t)
	adminID, admin := f.putUser(authz.RoleAdmin, "admin@example.com")

	_, _, err := f.svc.UpdateAdmin(t.Context(), admin, adminID, service.AdminUpdateInput{
		Status: ptr(entity.UserStatusDisabled),
	})
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, derr.KindUnprocessable, de.Kind)
	require.NotEmpty(t, de.Details)
	assert.Equal(t, "self_deactivation", de.Details[0].Code)

	stored, ok := f.users.Get(adminID)
	require.True(t, ok)
	assert.Equal(t, entity.UserStatusActive, stored.Status)
}

// Um admin continua podendo mexer em outro admin: se dois quiserem se rebaixar
// mutuamente, e decisao deles, nao acidente.
func TestUpdateAdmin_PodeRebaixarOutroAdmin(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin1@example.com")
	outro, _ := f.putUser(authz.RoleAdmin, "admin2@example.com")

	updated, _, err := f.svc.UpdateAdmin(t.Context(), admin, outro, service.AdminUpdateInput{
		Role: ptr("viewer"),
	})
	require.NoError(t, err)
	assert.Equal(t, authz.RoleViewer, updated.Role)
}

// O admin pode mudar o proprio escopo e o proprio nome de exibicao — a trava e so
// sobre role e status.
func TestUpdateAdmin_PodeMudarOProprioEscopo(t *testing.T) {
	f := newUserFixture(t)
	adminID, admin := f.putUser(authz.RoleAdmin, "admin@example.com")

	updated, _, err := f.svc.UpdateAdmin(t.Context(), admin, adminID, service.AdminUpdateInput{
		ScopeAllStores: ptr(false),
	})
	require.NoError(t, err)
	assert.False(t, updated.ScopeAllStores)
}

func TestUpdateAdmin_RoleInvalida(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	alvo, _ := f.putUser(authz.RoleViewer, "viewer@example.com")

	for _, role := range []string{"superadmin", "Admin", "", "root"} {
		t.Run("role="+role, func(t *testing.T) {
			_, _, err := f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
				Role: ptr(role),
			})
			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrValidation),
				"role fora da lista e 400, nao default silencioso")

			var de *derr.Error
			require.True(t, errors.As(err, &de))
			assert.Equal(t, "role", de.Details[0].Field)
		})
	}
}

func TestUpdateAdmin_StatusInvalido(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	alvo, _ := f.putUser(authz.RoleViewer, "viewer@example.com")

	_, _, err := f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
		Status: ptr("pendente"),
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrValidation))
}

func TestUpdateAdmin_UsuarioInexistente(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")

	_, _, err := f.svc.UpdateAdmin(t.Context(), admin, uuid.New(), service.AdminUpdateInput{
		Role: ptr("editor"),
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrNotFound))
}

func TestUpdateAdmin_EscopoPorLoja(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	alvo, _ := f.putUser(authz.RoleEditor, "editor@example.com")

	lojaA := f.userStores.AddStore()
	lojaB := f.userStores.AddStore()

	updated, storeIDs, err := f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
		ScopeAllStores: ptr(false),
		StoreIDs:       &[]uuid.UUID{lojaA, lojaB},
	})
	require.NoError(t, err)

	assert.False(t, updated.ScopeAllStores)
	assert.ElementsMatch(t, []uuid.UUID{lojaA, lojaB}, storeIDs)
}

func TestUpdateAdmin_LojaInexistenteDa422(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	alvo, _ := f.putUser(authz.RoleEditor, "editor@example.com")

	loja := f.userStores.AddStore()
	fantasma := uuid.New()

	_, _, err := f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
		ScopeAllStores: ptr(false),
		StoreIDs:       &[]uuid.UUID{loja, fantasma},
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrUnprocessable))

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	require.Len(t, de.Details, 1, "so a loja inexistente aparece")
	assert.Equal(t, "store_ids", de.Details[0].Field)
	assert.Equal(t, fantasma.String(), de.Details[0].Message)
}

// store_ids com escopo total e contradicao: o escopo total ja alcanca tudo.
func TestUpdateAdmin_StoreIDsComEscopoTotalDa422(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	alvo, _ := f.putUser(authz.RoleEditor, "editor@example.com")
	loja := f.userStores.AddStore()

	_, _, err := f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
		ScopeAllStores: ptr(true),
		StoreIDs:       &[]uuid.UUID{loja},
	})
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, derr.KindUnprocessable, de.Kind)
	assert.Equal(t, "not_applicable", de.Details[0].Code)
}

// Ao voltar para escopo total, os vinculos antigos sao apagados. Guardar faria um
// futuro scope_all_stores=false restaurar em silencio um acesso que ninguem pediu
// de novo.
func TestUpdateAdmin_EscopoTotalLimpaOsVinculos(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	alvo, _ := f.putUser(authz.RoleEditor, "editor@example.com")
	loja := f.userStores.AddStore()

	_, storeIDs, err := f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
		ScopeAllStores: ptr(false),
		StoreIDs:       &[]uuid.UUID{loja},
	})
	require.NoError(t, err)
	require.Len(t, storeIDs, 1)

	_, storeIDs, err = f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
		ScopeAllStores: ptr(true),
	})
	require.NoError(t, err)
	assert.Empty(t, storeIDs)

	// Voltando para escopo por loja, o usuario comeca sem loja nenhuma.
	_, storeIDs, err = f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
		ScopeAllStores: ptr(false),
	})
	require.NoError(t, err)
	assert.Empty(t, storeIDs, "o escopo antigo nao pode voltar sozinho")
}

func TestUpdateAdmin_ListaVaziaDeStoreIDsRemoveTudo(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	alvo, _ := f.putUser(authz.RoleEditor, "editor@example.com")
	loja := f.userStores.AddStore()

	_, _, err := f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
		ScopeAllStores: ptr(false), StoreIDs: &[]uuid.UUID{loja},
	})
	require.NoError(t, err)

	_, storeIDs, err := f.svc.UpdateAdmin(t.Context(), admin, alvo, service.AdminUpdateInput{
		StoreIDs: &[]uuid.UUID{},
	})
	require.NoError(t, err)
	assert.Empty(t, storeIDs)
}

func TestList(t *testing.T) {
	f := newUserFixture(t)
	f.putUser(authz.RoleAdmin, "admin@example.com")
	f.putUser(authz.RoleEditor, "editor@example.com")
	f.putUser(authz.RoleViewer, "viewer@example.com")

	users, err := f.svc.List(t.Context())
	require.NoError(t, err)
	assert.Len(t, users, 3)
}

func TestSetRole(t *testing.T) {
	f := newUserFixture(t)
	id, _ := f.putUser(authz.RoleViewer, "viewer@example.com")

	// O CLI aceita o e-mail em qualquer caixa, como todo o resto.
	updated, err := f.svc.SetRole(t.Context(), "  VIEWER@Example.com  ", authz.RoleAdmin)
	require.NoError(t, err)
	assert.Equal(t, id, updated.ID)
	assert.Equal(t, authz.RoleAdmin, updated.Role)
}

// SetRole nao tem a trava de auto-rebaixamento: e o CLI, a saida de emergencia
// para quando a instalacao ficou sem admin.
func TestSetRole_RebaixaAdminSemTrava(t *testing.T) {
	f := newUserFixture(t)
	f.putUser(authz.RoleAdmin, "admin@example.com")

	updated, err := f.svc.SetRole(t.Context(), "admin@example.com", authz.RoleViewer)
	require.NoError(t, err)
	assert.Equal(t, authz.RoleViewer, updated.Role)
}

func TestSetRole_RoleInvalida(t *testing.T) {
	f := newUserFixture(t)
	f.putUser(authz.RoleViewer, "viewer@example.com")

	_, err := f.svc.SetRole(t.Context(), "viewer@example.com", authz.Role("superadmin"))
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrValidation))
}

func TestSetRole_UsuarioInexistente(t *testing.T) {
	f := newUserFixture(t)

	_, err := f.svc.SetRole(t.Context(), "ninguem@example.com", authz.RoleAdmin)
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrNotFound))
}

// --- F3.1: criacao por admin ---

func TestCreate(t *testing.T) {
	f := newUserFixture(t)
	adminID, admin := f.putUser(authz.RoleAdmin, "admin@example.com")

	created, storeIDs, err := f.svc.Create(t.Context(), admin, service.CreateInput{
		Name: "  Bia Editora  ", Email: "  BIA@Example.COM ",
		Password: validPassword, Role: "editor", ScopeAllStores: true,
	})
	require.NoError(t, err)

	assert.Equal(t, "Bia Editora", created.Name, "mesmo trim do Register")
	assert.Equal(t, "bia@example.com", created.Email, "mesma normalizacao do Register")
	assert.Equal(t, authz.RoleEditor, created.Role)
	assert.True(t, created.ScopeAllStores)
	assert.Equal(t, entity.UserStatusActive, created.Status)
	assert.Contains(t, created.PasswordHash, "$argon2id$", "mesmo hashing do Register")
	assert.Empty(t, storeIDs)

	require.NotNil(t, created.CreatedBy)
	assert.Equal(t, adminID, *created.CreatedBy)
}

// O auto-registro nao tem criador; a criacao por admin tem. E o mesmo caminho de
// codigo, com CreatedBy diferente.
func TestCreate_RegisterNaoTemCriador(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")

	porAdmin, _, err := f.svc.Create(t.Context(), admin, service.CreateInput{
		Name: "Bia", Email: "bia@example.com",
		Password: validPassword, Role: "editor", ScopeAllStores: true,
	})
	require.NoError(t, err)
	assert.NotNil(t, porAdmin.CreatedBy)

	auth := service.NewAuthService(f.users, testsupport.NewSessionRepo(f.users), f.hasher,
		zerolog.New(io.Discard), service.AuthOptions{
			SessionTTL: 168 * time.Hour, SessionAbsoluteTTL: 720 * time.Hour,
		})
	porRegistro, err := auth.Register(t.Context(), service.RegisterInput{
		Name: "Caio", Email: "caio@example.com", Password: validPassword,
	})
	require.NoError(t, err)
	assert.Nil(t, porRegistro.CreatedBy)
	assert.Equal(t, authz.RoleViewer, porRegistro.Role, "auto-registro nasce viewer")
}

// Um admin pode criar outro admin. A trava do UpdateAdmin (nao rebaixar a si
// mesmo) e o que garante que nunca falta admin.
func TestCreate_AdminCriaAdmin(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")

	created, _, err := f.svc.Create(t.Context(), admin, service.CreateInput{
		Name: "Outro Admin", Email: "admin2@example.com",
		Password: validPassword, Role: "admin", ScopeAllStores: true,
	})
	require.NoError(t, err)
	assert.Equal(t, authz.RoleAdmin, created.Role)
}

func TestCreate_RoleInvalida(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")

	for _, role := range []string{"superadmin", "Admin", "", "root"} {
		t.Run("role="+role, func(t *testing.T) {
			_, _, err := f.svc.Create(t.Context(), admin, service.CreateInput{
				Name: "Bia", Email: "bia@example.com",
				Password: validPassword, Role: role, ScopeAllStores: true,
			})
			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrValidation),
				"role fora da lista e 400, nunca default silencioso")

			var de *derr.Error
			require.True(t, errors.As(err, &de))
			assert.Equal(t, "role", de.Details[0].Field)
		})
	}
}

func TestCreate_EmailDuplicado409(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	f.putUser(authz.RoleViewer, "bia@example.com")

	_, _, err := f.svc.Create(t.Context(), admin, service.CreateInput{
		Name: "Outra Bia", Email: "BIA@EXAMPLE.COM",
		Password: validPassword, Role: "editor", ScopeAllStores: true,
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrConflict), "duplicado ignorando caixa")
}

func TestCreate_ValidacoesDeFormato(t *testing.T) {
	tests := []struct {
		name      string
		in        service.CreateInput
		wantField string
	}{
		{"nome curto", service.CreateInput{Name: "A", Email: "b@c.com", Password: validPassword, Role: "editor"}, "name"},
		{"email invalido", service.CreateInput{Name: "Bia", Email: "nao-e-email", Password: validPassword, Role: "editor"}, "email"},
		{"senha de 8", service.CreateInput{Name: "Bia", Email: "b@c.com", Password: "12345678", Role: "editor"}, "password"},
		{"senha vazia", service.CreateInput{Name: "Bia", Email: "b@c.com", Password: "", Role: "editor"}, "password"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newUserFixture(t)
			_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")

			_, _, err := f.svc.Create(t.Context(), admin, tt.in)
			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrValidation))

			var de *derr.Error
			require.True(t, errors.As(err, &de))
			require.NotEmpty(t, de.Details)
			assert.Equal(t, tt.wantField, de.Details[0].Field)
		})
	}
}

func TestCreate_ComEscopoPorLoja(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	loja := f.userStores.AddStore()

	created, storeIDs, err := f.svc.Create(t.Context(), admin, service.CreateInput{
		Name: "Bia", Email: "bia@example.com", Password: validPassword,
		Role: "editor", ScopeAllStores: false, StoreIDs: &[]uuid.UUID{loja},
	})
	require.NoError(t, err)
	assert.False(t, created.ScopeAllStores)
	assert.Equal(t, []uuid.UUID{loja}, storeIDs)
}

// store_ids e validado **antes** de criar: senao um id ruim deixaria um usuario
// no banco com a requisicao respondendo erro.
func TestCreate_LojaInexistenteNaoDeixaUsuarioOrfao(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")

	antes, err := f.svc.List(t.Context())
	require.NoError(t, err)

	_, _, err = f.svc.Create(t.Context(), admin, service.CreateInput{
		Name: "Bia", Email: "bia@example.com", Password: validPassword,
		Role: "editor", ScopeAllStores: false, StoreIDs: &[]uuid.UUID{uuid.New()},
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrUnprocessable))

	depois, err := f.svc.List(t.Context())
	require.NoError(t, err)
	assert.Len(t, depois, len(antes), "nenhum usuario pode ter sido criado")
}

func TestCreate_StoreIDsComEscopoTotal422(t *testing.T) {
	f := newUserFixture(t)
	_, admin := f.putUser(authz.RoleAdmin, "admin@example.com")
	loja := f.userStores.AddStore()

	_, _, err := f.svc.Create(t.Context(), admin, service.CreateInput{
		Name: "Bia", Email: "bia@example.com", Password: validPassword,
		Role: "editor", ScopeAllStores: true, StoreIDs: &[]uuid.UUID{loja},
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrUnprocessable))
}
