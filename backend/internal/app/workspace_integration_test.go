//go:build integration

package app

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuth_SessaoLoginTrocaDeEmpresaELogout(t *testing.T) {
	ta := newTestAPI(t)
	anon := ta.client(t)
	status, body := anon.do(http.MethodGet, "/api/auth/session", nil)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "UNAUTHENTICATED", errorCode(t, body))

	status, body = anon.do(http.MethodPost, "/api/auth/login", map[string]string{"email": "mariana@demo.prateleira.test", "password": "errada"})
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "INVALID_CREDENTIALS", errorCode(t, body))

	c := ta.login(t, "mariana@demo.prateleira.test")
	var session SessionPayload
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/auth/session", nil, &session))
	assert.Equal(t, "Mariana Costa", session.User.Name)
	require.Len(t, session.Companies, 2)
	assert.Equal(t, "horizonte", *session.ActiveCompanyID)
	assert.Equal(t, RoleManager, session.Companies[0].Role)
	assert.NotContains(t, session.Companies[0].Permissions, PermPlatformManage)
	assert.Equal(t, RoleOperator, session.Companies[1].Role)

	// Cabeçalho de outra empresa (sem trocar a ativa) é 403, como no mock.
	c.company = "aurora"
	status, body = c.do(http.MethodGet, "/api/workspace", nil)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "FORBIDDEN", errorCode(t, body))

	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPost, "/api/auth/company", map[string]string{"companyId": "aurora"}, &session))
	assert.Equal(t, "aurora", *session.ActiveCompanyID)
	var workspace struct {
		Stores     []Store  `json:"stores"`
		Categories []string `json:"categories"`
	}
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/workspace", nil, &workspace))
	assert.Len(t, workspace.Stores, 8)
	assert.Equal(t, []string{"Cervejas", "Limpeza", "Mercearia", "Laticínios", "Congelados"}, workspace.Categories)

	// Operadora no Aurora não gerencia lojas.
	status, _ = c.do(http.MethodPost, "/api/stores", map[string]any{})
	assert.Equal(t, http.StatusForbidden, status)

	status, _ = c.do(http.MethodPost, "/api/auth/company", map[string]string{"companyId": "inexistente"})
	assert.Equal(t, http.StatusForbidden, status)

	status, _ = c.do(http.MethodPost, "/api/auth/logout", nil)
	assert.Equal(t, http.StatusNoContent, status)
	status, _ = c.do(http.MethodGet, "/api/auth/session", nil)
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestAuth_DesafiosDasContasDeDemonstracao(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.client(t)
	login := func(email string) (int, []byte) {
		return c.do(http.MethodPost, "/api/auth/login", map[string]string{"email": email, "password": DemoPassword})
	}

	status, body := login("bloqueada@demo.prateleira.test")
	assert.Equal(t, http.StatusLocked, status)
	assert.Equal(t, "ACCOUNT_LOCKED", errorCode(t, body))

	status, body = login("verificar@demo.prateleira.test")
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "EMAIL_VERIFICATION_REQUIRED", errorCode(t, body))
	status, body = c.do(http.MethodPost, "/api/auth/verify-email", map[string]string{"token": "outro"})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "INVALID_CHALLENGE", errorCode(t, body))
	status, _ = c.do(http.MethodPost, "/api/auth/verify-email", map[string]string{"token": "demonstracao"})
	assert.Equal(t, http.StatusOK, status)
	status, _ = login("verificar@demo.prateleira.test")
	assert.Equal(t, http.StatusOK, status)
	// O token não serve de novo.
	status, _ = c.do(http.MethodPost, "/api/auth/verify-email", map[string]string{"token": "demonstracao"})
	assert.Equal(t, http.StatusUnprocessableEntity, status)

	mfa := ta.client(t)
	status, body = mfa.do(http.MethodPost, "/api/auth/login", map[string]string{"email": "mfa@demo.prateleira.test", "password": DemoPassword})
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "MFA_REQUIRED", errorCode(t, body))
	status, _ = mfa.do(http.MethodPost, "/api/auth/mfa", map[string]string{"code": "000000"})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	code, err := TOTPCode(DemoMFASecret, time.Now())
	require.NoError(t, err)
	var result struct {
		Session SessionPayload `json:"session"`
	}
	require.Equal(t, http.StatusOK, mfa.doJSON(http.MethodPost, "/api/auth/mfa", map[string]string{"code": code}, &result))
	assert.Equal(t, "mfa@demo.prateleira.test", result.Session.User.Email)
	status, _ = mfa.do(http.MethodGet, "/api/auth/session", nil)
	assert.Equal(t, http.StatusOK, status)

	// Recuperação: mesma resposta para e-mail existente ou não.
	var first, second map[string]string
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPost, "/api/auth/forgot-password", map[string]string{"email": "mariana@demo.prateleira.test"}, &first))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPost, "/api/auth/forgot-password", map[string]string{"email": "ninguem@demo.prateleira.test"}, &second))
	assert.Equal(t, first, second)

	token, err := ta.createChallenge(t.Context(), ta.userID(t, "lucas@demo.prateleira.test"), "reset-password", time.Hour)
	require.NoError(t, err)
	status, body = c.do(http.MethodPost, "/api/auth/reset-password", map[string]string{"token": token, "password": "curta"})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "INVALID_PASSWORD", errorCode(t, body))
	status, _ = c.do(http.MethodPost, "/api/auth/reset-password", map[string]string{"token": token, "password": "Senha-Nova-2026!"})
	assert.Equal(t, http.StatusOK, status)
	status, _ = c.do(http.MethodPost, "/api/auth/login", map[string]string{"email": "lucas@demo.prateleira.test", "password": "Senha-Nova-2026!"})
	assert.Equal(t, http.StatusOK, status)
}

func (ta *testAPI) userID(t *testing.T, email string) (id [16]byte) {
	t.Helper()
	user, err := ta.findUserByEmail(t.Context(), email)
	require.NoError(t, err)
	return user.ID
}

func TestStores_ListaFiltraCriaEAtualiza(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	var page Page[Store]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/stores?pageSize=5", nil, &page))
	assert.EqualValues(t, 24, page.Total)
	assert.Equal(t, "horizonte-loja-1", page.Items[0].ID)
	assert.Equal(t, []string{"horizonte-urban"}, page.Items[0].ClusterIDs)

	// As 24 lojas percorrem as 12 cidades duas vezes (a segunda volta é Express).
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/stores?search=curitiba&region=Sul", nil, &page))
	assert.EqualValues(t, 4, page.Total)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/stores?search=CAMBUI&banner=Horizonte", nil, &page))
	assert.EqualValues(t, 1, page.Total, "a busca ignora acentos e caixa")

	status, body := c.do(http.MethodGet, "/api/stores/horizonte-loja-2?storeId=horizonte-loja-1", nil)
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "STORE_NOT_FOUND", errorCode(t, body))

	fields := map[string]any{
		"code": " hz-test ", "name": "Horizonte Teste", "banner": "Horizonte", "region": "Capital",
		"city": "São Paulo", "state": "SP", "format": "Supermercado", "salesArea": 750,
		"owner": "Mariana Costa", "active": true, "notes": "",
	}
	var created Store
	require.Equal(t, http.StatusCreated, c.doJSON(http.MethodPost, "/api/stores", fields, &created))
	assert.Equal(t, "hz-test", created.Code, "textos chegam aparados")
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/stores?pageSize=1", nil, &page))
	assert.Equal(t, created.ID, page.Items[0].ID, "loja nova aparece no início, como no mock")

	fields["code"] = "HZ-TEST"
	status, body = c.do(http.MethodPost, "/api/stores", fields)
	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, "DUPLICATE_STORE_CODE", errorCode(t, body))

	fields["state"] = "sp"
	status, body = c.do(http.MethodPost, "/api/stores", fields)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "INVALID_STORE", errorCode(t, body))

	fields["state"] = "SP"
	fields["name"] = "Horizonte Teste Renomeada"
	var updated Store
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/stores/horizonte-loja-1", map[string]any{
		"code": "HO-001", "name": "Horizonte Paulista 2", "banner": "Horizonte", "region": "Capital",
		"city": "São Paulo", "state": "SP", "format": "Supermercado", "salesArea": 650,
		"owner": "Mariana Costa", "active": false, "notes": "reforma",
	}, &updated))
	assert.False(t, updated.Active)
	assert.Equal(t, []string{"horizonte-urban"}, updated.ClusterIDs, "a edição preserva os clusters")
}

func TestPlanogramas_PublicacoesNotificacoesEPainel(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	var plans Page[Planogram]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/planograms?pageSize=3", nil, &plans))
	assert.EqualValues(t, 250, plans.Total)
	assert.Equal(t, "horizonte-planograma-edicao", plans.Items[0].ID)
	assert.True(t, plans.Items[0].HasDocument)
	assert.Equal(t, "horizonte-planograma-referencia", plans.Items[1].ID)
	assert.Equal(t, "horizonte-pl-1", plans.Items[2].ID)

	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/planograms?search=refrigerantes&status=published&storeId=horizonte-loja-1", nil, &plans))
	require.NotEmpty(t, plans.Items)
	assert.Equal(t, "Refrigerantes – Linha regular", plans.Items[0].Name)
	for _, p := range plans.Items {
		assert.Contains(t, p.StoreIDs, "horizonte-loja-1")
	}
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/planograms?clusterId=horizonte-compact&pageSize=100", nil, &plans))
	assert.NotZero(t, plans.Total)

	var plan Planogram
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/planograms/horizonte-pl-1", nil, &plan))
	assert.Equal(t, "PL-288", plan.Code)

	var pubs Page[Publication]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/publications?status=active", nil, &pubs))
	assert.EqualValues(t, 36, pubs.Total)

	var notifications []notificationRow
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/notifications", nil, &notifications))
	require.Len(t, notifications, 5)
	assert.Equal(t, "horizonte-n-1", notifications[0].ID)
	assert.False(t, notifications[0].Read)
	status, _ := c.do(http.MethodPatch, "/api/notifications/horizonte-n-1/read", nil)
	assert.Equal(t, http.StatusNoContent, status)
	status, _ = c.do(http.MethodPatch, "/api/notifications/read-all", nil)
	assert.Equal(t, http.StatusNoContent, status)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/notifications", nil, &notifications))
	for _, n := range notifications {
		assert.True(t, n.Read)
	}

	status, data := c.do(http.MethodGet, "/api/dashboard?days=7&storeId=horizonte-loja-1", nil)
	require.Equal(t, http.StatusOK, status, "%s", data)
	var dashboard struct {
		Metrics      map[string]dashboardMetric `json:"metrics"`
		Trend        []dashboardPoint           `json:"trend"`
		Distribution map[string]int             `json:"distribution"`
		Attention    map[string]int             `json:"attention"`
	}
	require.NoError(t, json.Unmarshal(data, &dashboard))
	assert.Equal(t, 1.0, dashboard.Metrics["stores"].Value)
	assert.Len(t, dashboard.Trend, 7)
	assert.Contains(t, dashboard.Attention, "Produtos sem imagem")
	assert.NotZero(t, dashboard.Distribution["published"])
}
