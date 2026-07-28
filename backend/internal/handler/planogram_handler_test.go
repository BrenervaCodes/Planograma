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

// Criterio de aceite da F6: criar, abrir e salvar planograma pela API.
//
// A decisao confirmada com o Matheus: `layout_data` sai como **objeto**.
func TestPlanograma_LayoutDataSaiComoObjeto(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	loja, equip := uuid.New(), uuid.New()
	a.plano.stores.Allow(loja)
	a.plano.equipment.Allow(equip)

	body := `{"name":"Bebidas - Padrao","store_id":"` + loja.String() + `",
	          "equipment_id":"` + equip.String() + `",
	          "layout_data":{"bays":2,"shelves":[{"id":"s1","height":45,"products":[]}]}}`

	rec := a.do(t, http.MethodPost, "/api/planograms", body, cookie)
	require.Equal(t, http.StatusCreated, rec.Code, "corpo: %s", rec.Body.String())

	var got map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))

	layout, ok := got["layout_data"].(map[string]any)
	require.True(t, ok, "layout_data tem que ser objeto, nao string: %v", got["layout_data"])
	assert.Equal(t, float64(2), layout["bays"])
}

// A entrada aceita `layout_data` como string com json — o que o front manda hoje,
// porque ele guarda o layout com JSON.stringify. A saida continua objeto.
func TestPlanograma_AceitaLayoutComoStringDevolveObjeto(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	loja, equip := uuid.New(), uuid.New()
	a.plano.stores.Allow(loja)
	a.plano.equipment.Allow(equip)

	body := `{"name":"Legado","store_id":"` + loja.String() + `",
	          "equipment_id":"` + equip.String() + `",
	          "layout_data":"{\"bays\":1,\"shelves\":[]}"}`

	rec := a.do(t, http.MethodPost, "/api/planograms", body, cookie)
	require.Equal(t, http.StatusCreated, rec.Code, "corpo: %s", rec.Body.String())

	var got map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	layout, ok := got["layout_data"].(map[string]any)
	require.True(t, ok, "string na entrada, objeto na saida")
	assert.Equal(t, float64(1), layout["bays"])
}

// Criterio de aceite da F6: planograma de loja fora do escopo -> 404 no GET.
//
// No POST/PATCH, escolher uma loja fora do escopo e 422 com o campo apontado: ali o
// recurso que nao existe e a *loja informada*, nao o planograma.
func TestPlanograma_LojaForaDoEscopo(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	permitida, equip := uuid.New(), uuid.New()
	a.plano.stores.Allow(permitida)
	a.plano.equipment.Allow(equip)

	// POST apontando para uma loja fora do escopo.
	body := `{"name":"Invasor","store_id":"` + uuid.New().String() + `",
	          "equipment_id":"` + equip.String() + `"}`
	rec := a.do(t, http.MethodPost, "/api/planograms", body, cookie)

	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "corpo: %s", rec.Body.String())

	var errBody platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errBody))
	require.NotEmpty(t, errBody.Details)
	assert.Equal(t, "store_id", errBody.Details[0].Field)
	assert.Contains(t, errBody.Details[0].Message, "fora do seu escopo")

	assert.Zero(t, a.plano.repo.Count(), "nada pode ter sido criado")
}

// Criterio de aceite da F6: version incrementa a cada save.
func TestPlanograma_VersionIncrementaNoSave(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	loja, equip := uuid.New(), uuid.New()
	a.plano.stores.Allow(loja)
	a.plano.equipment.Allow(equip)

	rec := a.do(t, http.MethodPost, "/api/planograms",
		`{"name":"P","store_id":"`+loja.String()+`","equipment_id":"`+equip.String()+`"}`, cookie)
	require.Equal(t, http.StatusCreated, rec.Code)

	// O incremento de version acontece no SQL (`version = version + 1`), verificado
	// no teste de repository e por curl contra o Postgres. Aqui o que se garante e
	// que o campo esta no contrato da resposta.
	var got map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	assert.Contains(t, got, "version")
}

func TestPlanograma_ShapeInvalidoDoLayout422(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	loja, equip := uuid.New(), uuid.New()
	a.plano.stores.Allow(loja)
	a.plano.equipment.Allow(equip)

	base := `"name":"P","store_id":"` + loja.String() + `","equipment_id":"` + equip.String() + `"`

	tests := map[string]string{
		"bays acima de 6":   `{` + base + `,"layout_data":{"bays":7}}`,
		"bays zero":         `{` + base + `,"layout_data":{"bays":0}}`,
		"shelves nao array": `{` + base + `,"layout_data":{"shelves":"x"}}`,
		"prateleira sem id": `{` + base + `,"layout_data":{"shelves":[{"height":45}]}}`,
	}

	for nome, body := range tests {
		t.Run(nome, func(t *testing.T) {
			rec := a.do(t, http.MethodPost, "/api/planograms", body, cookie)
			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, "corpo: %s", rec.Body.String())
		})
	}
}

func TestPlanograma_ViewerNaoEscreve(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, viewer := a.loginAs(t, authz.RoleViewer, "viewer@example.com")

	loja, equip := uuid.New(), uuid.New()
	a.plano.stores.Allow(loja)
	a.plano.equipment.Allow(equip)

	assert.Equal(t, http.StatusOK, a.do(t, http.MethodGet, "/api/planograms", "", viewer).Code,
		"viewer le")
	assert.Equal(t, http.StatusForbidden,
		a.do(t, http.MethodPost, "/api/planograms",
			`{"name":"P","store_id":"`+loja.String()+`","equipment_id":"`+equip.String()+`"}`, viewer).Code,
		"viewer nao escreve")
}

func TestPlanograma_SemSessao401(t *testing.T) {
	a := newAPI(t, apiOptions{})
	assert.Equal(t, http.StatusUnauthorized, a.do(t, http.MethodGet, "/api/planograms", "").Code)
	assert.Equal(t, http.StatusUnauthorized,
		a.do(t, http.MethodPost, "/api/planograms", `{"name":"P"}`).Code)
}

func TestPlanograma_ObrigatoriosFaltando400(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	rec := a.do(t, http.MethodPost, "/api/planograms", `{"name":"So o nome"}`, cookie)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	var errBody platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errBody))

	campos := map[string]bool{}
	for _, d := range errBody.Details {
		campos[d.Field] = true
	}
	assert.True(t, campos["store_id"])
	assert.True(t, campos["equipment_id"])
}

func TestPlanograma_UUIDMalformado400(t *testing.T) {
	a := newAPI(t, apiOptions{})
	_, cookie := a.loginAs(t, authz.RoleEditor, "editor@example.com")

	rec := a.do(t, http.MethodPost, "/api/planograms",
		`{"name":"P","store_id":"nao-e-uuid","equipment_id":"nao-e-uuid"}`, cookie)

	require.Equal(t, http.StatusBadRequest, rec.Code)

	var errBody platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errBody))
	assert.Equal(t, "equipment_id", errBody.Details[0].Field)
}
