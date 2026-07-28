package handler_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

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

// --- F3.1: POST /api/users ---

// Criterio de aceite: admin cria um editor -> 201, e o novo usuario loga.
//
// A outra metade do criterio — "e escreve" — depende de rota de escrita de
// dominio, que so existe na F4. O que da para afirmar aqui e que o novo usuario
// carrega as permissoes de escrita.
func TestUsersCreate_AdminCriaEditor(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, adminCookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")

	rec := a.do(t, http.MethodPost, "/api/users",
		`{"name":"Bia Editora","email":"  BIA@Example.COM ","password":"`+validPassword+`",
		  "role":"editor","scope_all_stores":true}`, adminCookie)

	require.Equal(t, http.StatusCreated, rec.Code, "corpo: %s", rec.Body.String())

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "Bia Editora", body["name"])
	assert.Equal(t, "bia@example.com", body["email"], "e-mail normalizado")
	assert.Equal(t, "editor", body["role"])
	assert.Equal(t, "active", body["status"])
	assert.Equal(t, true, body["scope_all_stores"])
	assert.NotEmpty(t, body["created_date"])

	// Nunca devolve password_hash.
	assert.NotContains(t, body, "password_hash")
	assert.NotContains(t, body, "password")
	assert.NotContains(t, rec.Body.String(), "argon2")

	// O novo usuario loga.
	login := a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"bia@example.com","password":"`+validPassword+`"}`)
	require.Equal(t, http.StatusOK, login.Code)

	// E carrega as permissoes de escrita de dominio.
	actor := a.actorFor(t, sessionCookie(t, login))
	require.NotNil(t, actor)
	assert.Equal(t, authz.RoleEditor, actor.Role)
	for _, p := range []authz.Perm{authz.StoreWrite, authz.ProductWrite, authz.PlanoWrite, authz.FileWrite} {
		assert.True(t, actor.Can(p), "o editor criado tem que poder %s", p)
	}
	assert.False(t, actor.Can(authz.UserManage), "editor nao gerencia usuarios")
}

// Criterio de aceite: editor ou viewer chamando POST /api/users -> 403.
func TestUsersCreate_SemPermissao403(t *testing.T) {
	for _, role := range []authz.Role{authz.RoleEditor, authz.RoleViewer} {
		t.Run(string(role), func(t *testing.T) {
			a := newAPI(t, apiOptions{})
			_, cookie := a.loginAs(t, role, "quem@example.com")

			rec := a.do(t, http.MethodPost, "/api/users",
				`{"name":"Bia","email":"bia@example.com","password":"`+validPassword+`","role":"admin"}`,
				cookie)

			require.Equal(t, http.StatusForbidden, rec.Code)

			var body platform.ErrorBody
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, "forbidden", body.Error)

			// E nada foi criado.
			_, err := a.users.FindByEmail(t.Context(), "bia@example.com")
			assert.Error(t, err)
		})
	}
}

func TestUsersCreate_SemSessao401(t *testing.T) {
	a := newAPI(t, apiOptions{})

	rec := a.do(t, http.MethodPost, "/api/users",
		`{"name":"Bia","email":"bia@example.com","password":"`+validPassword+`","role":"admin"}`)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

// Criterio de aceite: e-mail repetido -> 409.
func TestUsersCreate_EmailRepetido409(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")
	a.putUser(t, "bia@example.com", validPassword)

	rec := a.do(t, http.MethodPost, "/api/users",
		`{"name":"Outra Bia","email":"BIA@EXAMPLE.COM","password":"`+validPassword+`","role":"editor"}`,
		cookie)

	require.Equal(t, http.StatusConflict, rec.Code)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "conflict", body.Error)
	require.NotEmpty(t, body.Details)
	assert.Equal(t, "email", body.Details[0].Field)
	assert.Equal(t, "duplicated", body.Details[0].Code)
}

// Criterio de aceite: senha de 8 caracteres -> 400 com details apontando o campo.
func TestUsersCreate_SenhaCurta400(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")

	rec := a.do(t, http.MethodPost, "/api/users",
		`{"name":"Bia","email":"bia@example.com","password":"12345678","role":"editor"}`, cookie)

	require.Equal(t, http.StatusBadRequest, rec.Code)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "validation_error", body.Error)
	require.NotEmpty(t, body.Details)
	assert.Equal(t, "password", body.Details[0].Field)
	assert.Contains(t, body.Details[0].Message, "12", "a mensagem tem que dizer o minimo")
}

// Criterio de aceite: role "superadmin" -> 400.
func TestUsersCreate_RoleInvalida400(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")

	for _, corpo := range []string{
		`{"name":"Bia","email":"bia@example.com","password":"` + validPassword + `","role":"superadmin"}`,
		`{"name":"Bia","email":"bia@example.com","password":"` + validPassword + `","role":""}`,
		// role ausente tambem e 400: nao existe default.
		`{"name":"Bia","email":"bia@example.com","password":"` + validPassword + `"}`,
	} {
		rec := a.do(t, http.MethodPost, "/api/users", corpo, cookie)
		require.Equal(t, http.StatusBadRequest, rec.Code, "corpo: %s", corpo)

		var body platform.ErrorBody
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "role", body.Details[0].Field)
	}
}

func TestUsersCreate_AdminCriaAdminQueGerencia(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")

	rec := a.do(t, http.MethodPost, "/api/users",
		`{"name":"Outro Admin","email":"admin2@example.com","password":"`+validPassword+`",
		  "role":"admin","scope_all_stores":true}`, cookie)
	require.Equal(t, http.StatusCreated, rec.Code)

	login := a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"admin2@example.com","password":"`+validPassword+`"}`)
	require.Equal(t, http.StatusOK, login.Code)

	assert.Equal(t, http.StatusOK,
		a.do(t, http.MethodGet, "/api/users", "", sessionCookie(t, login)).Code,
		"o admin criado gerencia usuarios")
}

func TestUsersCreate_ComEscopoPorLoja(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")
	loja := a.userStores.AddStore()

	rec := a.do(t, http.MethodPost, "/api/users",
		`{"name":"Bia","email":"bia@example.com","password":"`+validPassword+`",
		  "role":"editor","scope_all_stores":false,"store_ids":["`+loja.String()+`"]}`, cookie)

	require.Equal(t, http.StatusCreated, rec.Code, "corpo: %s", rec.Body.String())

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, false, body["scope_all_stores"])
	assert.Equal(t, []any{loja.String()}, body["store_ids"])

	login := a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"bia@example.com","password":"`+validPassword+`"}`)
	require.Equal(t, http.StatusOK, login.Code)

	actor := a.actorFor(t, sessionCookie(t, login))
	require.NotNil(t, actor)
	assert.Equal(t, []uuid.UUID{loja}, actor.StoreIDs)
}

func TestUsersCreate_LojaInexistente422(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")
	fantasma := uuid.New()

	rec := a.do(t, http.MethodPost, "/api/users",
		`{"name":"Bia","email":"bia@example.com","password":"`+validPassword+`",
		  "role":"editor","scope_all_stores":false,"store_ids":["`+fantasma.String()+`"]}`, cookie)

	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "store_ids", body.Details[0].Field)
	assert.Equal(t, fantasma.String(), body.Details[0].Message)

	// Nenhum usuario orfao ficou para tras.
	_, err := a.users.FindByEmail(t.Context(), "bia@example.com")
	assert.Error(t, err)
}

// A rota roda Argon2 (64 MiB, ~100 ms). Sem limite por usuario, um laco aqui
// derruba o processo por memoria antes de o limite global de 600/min reclamar.
func TestUsersCreate_RateLimitPorUsuario(t *testing.T) {
	a := newAPI(t, apiOptions{authLimit: platform.RateLimit{Count: 4, Window: 15 * time.Minute}})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")

	var ultimo int
	for i := range 10 {
		rec := a.do(t, http.MethodPost, "/api/users",
			`{"name":"Usuario `+strconv.Itoa(i)+`","email":"u`+strconv.Itoa(i)+`@example.com",
			  "password":"`+validPassword+`","role":"viewer","scope_all_stores":true}`, cookie)
		ultimo = rec.Code
	}
	assert.Equal(t, http.StatusTooManyRequests, ultimo)
}

// O log registra quem criou quem, sem vazar a senha.
func TestUsersCreate_AuditaSemVazarSenha(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleAdmin, "admin@example.com")

	rec := a.do(t, http.MethodPost, "/api/users",
		`{"name":"Bia","email":"bia@example.com","password":"`+validPassword+`",
		  "role":"editor","scope_all_stores":true}`, cookie)
	require.Equal(t, http.StatusCreated, rec.Code)

	logs := a.logs.String()
	assert.Contains(t, logs, "usuario criado por admin")
	assert.Contains(t, logs, "created_id")
	assert.NotContains(t, logs, validPassword)
	assert.NotContains(t, logs, "$argon2id$")
}
