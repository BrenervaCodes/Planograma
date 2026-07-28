package handler_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/platform"
)

// loginAs insere um usuario com a role dada e devolve o cookie de sessao dele.
func (a *api) loginAs(t *testing.T, role authz.Role, email string) (uuid.UUID, *http.Cookie) {
	t.Helper()

	id := a.putUser(t, email, validPassword)
	u, ok := a.users.Get(id)
	require.True(t, ok)
	u.Role = role
	a.users.Put(u)

	rec := a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"`+email+`","password":"`+validPassword+`"}`)
	require.Equal(t, http.StatusOK, rec.Code, "corpo: %s", rec.Body.String())

	cookie := sessionCookie(t, rec)
	require.NotNil(t, cookie)
	return id, cookie
}

// Criterio de aceite da F3: viewer em rota de escrita -> 403.
//
// Na F3 a unica rota mutante com permissao e o PATCH /api/users/{id}; as rotas de
// escrita de dominio chegam na F4 e passam pelo mesmo RequirePerm.
func TestUsers_ViewerEmRotaDeEscrita403(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleViewer, "viewer@example.com")
	alvo := a.putUser(t, "alvo@example.com", validPassword)

	rec := a.do(t, http.MethodPatch, "/api/users/"+alvo.String(), `{"role":"editor"}`, cookie)

	require.Equal(t, http.StatusForbidden, rec.Code)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "forbidden", body.Error)
	require.NotEmpty(t, body.Details)
	assert.Equal(t, "user:manage", body.Details[0].Message)

	// Nada mudou.
	stored, ok := a.users.Get(alvo)
	require.True(t, ok)
	assert.Equal(t, authz.RoleViewer, stored.Role)
}

// Editor tambem nao gerencia usuarios: quem decide quem tem acesso e admin.
func TestUsers_EditorNaoGerencia403(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")
	alvo := a.putUser(t, "alvo@example.com", validPassword)

	assert.Equal(t, http.StatusForbidden,
		a.do(t, http.MethodGet, "/api/users", "", cookie).Code)
	assert.Equal(t, http.StatusForbidden,
		a.do(t, http.MethodPatch, "/api/users/"+alvo.String(), `{"role":"admin"}`, cookie).Code)
}

// Sem sessao e 401, nao 403: "nao sei quem voce e" e diferente de "sei e voce nao
// pode".
func TestUsers_SemSessao401(t *testing.T) {
	a := newAPI(t, apiOptions{})
	alvo := a.putUser(t, "alvo@example.com", validPassword)

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/users", ""},
		{http.MethodPatch, "/api/users/" + alvo.String(), `{"role":"editor"}`},
	} {
		rec := a.do(t, tc.method, tc.path, tc.body)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "%s %s", tc.method, tc.path)
	}
}

func TestUsers_AdminLista(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")
	a.putUser(t, "editor@example.com", validPassword)

	rec := a.do(t, http.MethodGet, "/api/users", "", cookie)
	require.Equal(t, http.StatusOK, rec.Code)

	// Array puro, nao envelope {data, meta} — e o que o front consome.
	var users []map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &users))
	assert.Len(t, users, 2)

	for _, u := range users {
		assert.NotContains(t, u, "password_hash")
		assert.Contains(t, u, "status")
		assert.Contains(t, u, "scope_all_stores")
		assert.Contains(t, u, "created_date")
	}
	assert.NotContains(t, rec.Body.String(), "argon2")
}

func TestUsers_AdminPatch(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")
	alvo := a.putUser(t, "alvo@example.com", validPassword)

	rec := a.do(t, http.MethodPatch, "/api/users/"+alvo.String(),
		`{"role":"editor","status":"disabled"}`, cookie)

	require.Equal(t, http.StatusOK, rec.Code, "corpo: %s", rec.Body.String())

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "editor", body["role"])
	assert.Equal(t, "disabled", body["status"])
	assert.NotContains(t, body, "password_hash")

	stored, ok := a.users.Get(alvo)
	require.True(t, ok)
	assert.Equal(t, authz.RoleEditor, stored.Role)
}

// O usuario rebaixado a disabled deixa de conseguir logar.
func TestUsers_DesativadoPerdeAcesso(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, adminCookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")
	alvoID, alvoCookie := a.loginAs(t, authz.RoleEditor, "alvo@example.com")

	require.Equal(t, http.StatusOK, a.do(t, http.MethodGet, "/api/auth/me", "", alvoCookie).Code)

	rec := a.do(t, http.MethodPatch, "/api/users/"+alvoID.String(),
		`{"status":"disabled"}`, adminCookie)
	require.Equal(t, http.StatusOK, rec.Code)

	assert.Equal(t, http.StatusUnauthorized,
		a.do(t, http.MethodGet, "/api/auth/me", "", alvoCookie).Code,
		"a sessao de um usuario desativado para de valer na proxima requisicao")
	assert.Equal(t, http.StatusUnauthorized,
		a.do(t, http.MethodPost, "/api/auth/login",
			`{"email":"alvo@example.com","password":"`+validPassword+`"}`).Code)
}

// A promocao vale na proxima requisicao: o middleware le a role do banco a cada
// chamada, nao de um token assinado no login.
func TestUsers_PromocaoValeNaProximaRequisicao(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, adminCookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")
	viewerID, viewerCookie := a.loginAs(t, authz.RoleViewer, "viewer@example.com")

	require.Equal(t, http.StatusForbidden,
		a.do(t, http.MethodGet, "/api/users", "", viewerCookie).Code)

	rec := a.do(t, http.MethodPatch, "/api/users/"+viewerID.String(),
		`{"role":"admin"}`, adminCookie)
	require.Equal(t, http.StatusOK, rec.Code)

	assert.Equal(t, http.StatusOK,
		a.do(t, http.MethodGet, "/api/users", "", viewerCookie).Code,
		"sem re-login: a role vem do banco a cada requisicao")
}

func TestUsers_AutoRebaixamento422(t *testing.T) {
	a := newAPI(t, apiOptions{})
	adminID, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")

	rec := a.do(t, http.MethodPatch, "/api/users/"+adminID.String(), `{"role":"viewer"}`, cookie)

	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "unprocessable_entity", body.Error)
	require.NotEmpty(t, body.Details)
	assert.Equal(t, "self_demotion", body.Details[0].Code)

	// Continua admin e continua conseguindo gerenciar.
	assert.Equal(t, http.StatusOK, a.do(t, http.MethodGet, "/api/users", "", cookie).Code)
}

func TestUsers_RoleInvalida400(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")
	alvo := a.putUser(t, "alvo@example.com", validPassword)

	rec := a.do(t, http.MethodPatch, "/api/users/"+alvo.String(), `{"role":"superadmin"}`, cookie)

	require.Equal(t, http.StatusBadRequest, rec.Code)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "validation_error", body.Error)
	assert.Equal(t, "role", body.Details[0].Field)
}

// Id malformado responde 404, como um id valido que nao existe: diferenciar os
// dois nao ajuda o cliente e ainda entrega informacao sobre o formato interno.
func TestUsers_IDMalformado404(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")

	assert.Equal(t, http.StatusNotFound,
		a.do(t, http.MethodPatch, "/api/users/nao-e-uuid", `{"role":"editor"}`, cookie).Code)
	assert.Equal(t, http.StatusNotFound,
		a.do(t, http.MethodPatch, "/api/users/"+uuid.New().String(), `{"role":"editor"}`, cookie).Code)
}

func TestUsers_StoreIDsMalformado400(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")
	alvo := a.putUser(t, "alvo@example.com", validPassword)

	rec := a.do(t, http.MethodPatch, "/api/users/"+alvo.String(),
		`{"scope_all_stores":false,"store_ids":["nao-e-uuid"]}`, cookie)

	require.Equal(t, http.StatusBadRequest, rec.Code)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "store_ids", body.Details[0].Field)
	assert.Equal(t, "invalid_uuid", body.Details[0].Code)
}

// Criterio de aceite da F3 (parte verificavel nesta fase): escopo por loja chega
// ao ator, carregado pelo middleware de sessao.
//
// A outra metade do criterio — "listas vazias" e "GET de planograma de outra loja
// -> 404" — depende de endpoints de dominio que so existem na F4/F6.
func TestUsers_EscopoPorLojaChegaAoAtor(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, adminCookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")
	editorID, editorCookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	lojaA := a.userStores.AddStore()
	lojaB := a.userStores.AddStore()

	rec := a.do(t, http.MethodPatch, "/api/users/"+editorID.String(),
		`{"scope_all_stores":false,"store_ids":["`+lojaA.String()+`"]}`, adminCookie)
	require.Equal(t, http.StatusOK, rec.Code, "corpo: %s", rec.Body.String())

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, false, body["scope_all_stores"])
	assert.Equal(t, []any{lojaA.String()}, body["store_ids"])

	// O ator da proxima requisicao do editor tem que trazer a loja.
	actor := a.actorFor(t, editorCookie)
	require.NotNil(t, actor)
	assert.False(t, actor.ScopeAllStores)
	assert.Equal(t, []uuid.UUID{lojaA}, actor.StoreIDs)
	assert.True(t, actor.HasStoreAccess(lojaA))
	assert.False(t, actor.HasStoreAccess(lojaB), "loja fora do escopo nao e alcancada")
}

// Escopo total nao paga a query de lojas: o caso comum nao deve custar uma ida
// extra ao banco por requisicao.
func TestUsers_EscopoTotalNaoCarregaLojas(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	actor := a.actorFor(t, cookie)
	require.NotNil(t, actor)
	assert.True(t, actor.ScopeAllStores)
	assert.Empty(t, actor.StoreIDs)
}
