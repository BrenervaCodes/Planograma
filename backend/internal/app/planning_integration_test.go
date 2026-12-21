//go:build integration

package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Casos de src/tests/planning.test.ts contra a API real.

const (
	planStore     = "horizonte-loja-1"
	planOther     = "horizonte-loja-2"
	planProject   = "horizonte-projeto-1"
	planReference = "horizonte-planograma-referencia"
	planEditable  = "horizonte-planograma-edicao"
	// Primeira alocação ativa da loja 1 com geometria configurada (modelo 2).
	planAssignment = "horizonte-loja-1-eq-1"
)

// call faz a requisição e confere o status; devolve o corpo.
func (c *client) planCall(method, path string, body any, want int) []byte {
	c.t.Helper()
	status, data := c.do(method, path, body)
	require.Equal(c.t, want, status, "%s %s: %s", method, path, data)
	return data
}

// fails confere status e código de erro.
func (c *client) planFails(method, path string, body any, want int, code string) {
	c.t.Helper()
	status, data := c.do(method, path, body)
	require.Equal(c.t, want, status, "%s %s: %s", method, path, data)
	assert.Equal(c.t, code, errorCode(c.t, data), "%s %s", method, path)
}

func planDecode[T any](t *testing.T, data []byte) T {
	t.Helper()
	var out T
	require.NoError(t, json.Unmarshal(data, &out), "corpo: %s", data)
	return out
}

// planJSON decodifica sem tipos, para comparar respostas como o toEqual dos
// testes do frontend (datas como texto, chaves ausentes ≠ null).
func planJSON(t *testing.T, data []byte) any {
	return planDecode[any](t, data)
}

func (c *client) planDraft(id string) PlanogramDraft {
	c.t.Helper()
	return planDecode[PlanogramDraft](c.t, c.planCall(http.MethodGet, "/api/planograms/"+id+"/draft", nil, http.StatusOK))
}

func draftPlacementJSON(p Placement) map[string]any {
	return map[string]any{
		"id": p.ID, "productId": p.ProductID, "shelfId": p.ShelfID, "x": p.X, "rotation": p.Rotation,
		"facings": p.Facings, "rows": p.Rows, "stacks": p.Stacks,
	}
}

func planAssignmentDraft(t *testing.T, c *client, project bool) PlanogramDraft {
	t.Helper()
	body := map[string]any{"name": "Exposição de dezembro", "storeId": planStore, "assignmentId": planAssignment}
	if project {
		body["projectId"] = planProject
	}
	return planDecode[PlanogramDraft](t, c.planCall(http.MethodPost, "/api/planograms", body, http.StatusCreated))
}

func TestPlanning_CopiaReferenciaParaOutraLojaComDisposicoesIndependentes(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	categories := planDecode[[]string](t, c.planCall(http.MethodGet, "/api/planogram-categories", nil, http.StatusOK))
	assert.Equal(t, []string{"Biscoitos", "Cafés", "Cervejas", "Congelados", "Higiene pessoal", "Laticínios",
		"Limpeza", "Mercearia", "Refrigerantes"}, categories, "ordem alfabética do português")

	refs := func(store string) Page[PlanogramReference] {
		return planDecode[Page[PlanogramReference]](t, c.planCall(http.MethodGet,
			"/api/stores/"+store+"/planogram-references?category=Refrigerantes&page=1&pageSize=10", nil, http.StatusOK))
	}
	assert.EqualValues(t, 0, refs(planStore).Total)
	page := refs(planOther)
	require.Len(t, page.Items, 1)
	reference := page.Items[0]
	assert.Equal(t, planReference, reference.ID)
	assert.Equal(t, 1, reference.Revision)
	c.planFails(http.MethodGet, "/api/stores/"+planOther+"/planogram-references?category=Inexistente", nil, http.StatusUnprocessableEntity, "INVALID_DRAFT_CATEGORY")
	c.planFails(http.MethodGet, "/api/stores/"+planOther+"/planogram-references?category=Refrigerantes&storeId="+planStore, nil, http.StatusNotFound, "REFERENCE_NOT_FOUND")

	sourceRaw := c.planCall(http.MethodGet, "/api/planograms/"+planReference+"/draft", nil, http.StatusOK)
	source := planDecode[PlanogramDraft](t, sourceRaw)
	origin := map[string]any{"kind": "copy", "storeId": planOther, "planogramId": reference.ID, "revision": reference.Revision}
	input := map[string]any{"name": "Cópia para Paulista", "storeId": planStore, "category": "Refrigerantes", "origin": origin}

	stale := map[string]any{"kind": "copy", "storeId": planOther, "planogramId": reference.ID, "revision": reference.Revision + 1}
	c.planFails(http.MethodPost, "/api/planograms", map[string]any{
		"name": "Cópia", "storeId": planStore, "category": "Refrigerantes", "origin": stale,
	}, http.StatusConflict, "STALE_REFERENCE")
	c.planFails(http.MethodPost, "/api/planograms?storeId="+planStore, input, http.StatusNotFound, "REFERENCE_NOT_FOUND")
	c.planFails(http.MethodPost, "/api/planograms", map[string]any{
		"name": "Cópia", "storeId": planStore, "category": "Cafés", "origin": origin,
	}, http.StatusNotFound, "REFERENCE_NOT_FOUND")

	raw := c.planCall(http.MethodPost, "/api/planograms", input, http.StatusCreated)
	result := planDecode[PlanogramDraft](t, raw)
	assert.Equal(t, []string{planStore}, result.Planogram.StoreIDs)
	assert.Equal(t, "draft", result.Planogram.Status)
	assert.Equal(t, "Refrigerantes", result.Planogram.Category)
	assert.Equal(t, "PL-R0001", result.Planogram.Code)
	assert.Equal(t, "Mariana Costa", result.Planogram.Owner)
	assert.True(t, result.Planogram.HasDocument)
	assert.Nil(t, result.Planogram.ProjectID)
	assert.Empty(t, result.ProjectStatus)
	assert.Equal(t, &DraftSource{Kind: "copy", StoreID: planOther, PlanogramID: planReference, Revision: 1}, result.Document.Source)
	assert.Empty(t, result.Document.Equipment.AssignmentID)
	assert.Equal(t, draftStructureName, result.Document.Equipment.Name)
	assert.Equal(t, source.Document.Equipment.Geometry.Modules, result.Document.Equipment.Geometry.Modules)
	assert.NotEqual(t, source.Document.Equipment.Geometry.Revision, result.Document.Equipment.Geometry.Revision)
	require.Len(t, result.Document.Placements, 1)
	placement := result.Document.Placements[0]
	assert.Equal(t, source.Document.Placements[0].Product, placement.Product)
	assert.NotEqual(t, source.Document.Placements[0].ID, placement.ID)
	// A resposta da criação é igual à leitura seguinte.
	assert.Equal(t, planJSON(t, raw), planJSON(t, c.planCall(http.MethodGet, "/api/planograms/"+result.Planogram.ID+"/draft", nil, http.StatusOK)))

	dims := result.Document.Equipment.Geometry.Dimensions
	dims.Width += 20
	write := draftPlacementJSON(placement)
	write["facings"] = 1
	saved := planDecode[PlanogramDraft](t, c.planCall(http.MethodPut, "/api/planograms/"+result.Planogram.ID+"/draft", map[string]any{
		"revision":   result.Document.Revision,
		"geometry":   map[string]any{"dimensions": dims, "modules": result.Document.Equipment.Geometry.Modules},
		"placements": []any{write},
	}, http.StatusOK))
	assert.Equal(t, 1, saved.Document.Placements[0].Facings)
	assert.Equal(t, 2, saved.Document.Revision)
	assert.Equal(t, dims, saved.Document.Equipment.Geometry.Dimensions)
	assert.Equal(t, planJSON(t, sourceRaw), planJSON(t, c.planCall(http.MethodGet, "/api/planograms/"+planReference+"/draft", nil, http.StatusOK)),
		"a referência não muda")
}

func TestPlanning_ModeloVazioEGravacaoDaEstrutura(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	fields := map[string]any{"name": "Modelo vazio", "category": "Cafés", "storeId": planStore, "origin": map[string]any{"kind": "blank"}}
	c.planFails(http.MethodPost, "/api/planograms", map[string]any{
		"name": "Modelo vazio", "category": "Categoria avulsa", "storeId": planStore, "origin": map[string]any{"kind": "blank"},
	}, http.StatusUnprocessableEntity, "INVALID_DRAFT_CATEGORY")
	c.planFails(http.MethodPost, "/api/planograms", map[string]any{"name": "Sem origem", "storeId": planStore}, http.StatusUnprocessableEntity, "INVALID_DRAFT")
	c.planFails(http.MethodPost, "/api/planograms", []byte("{"), http.StatusUnprocessableEntity, "INVALID_DRAFT")
	c.planFails(http.MethodPost, "/api/planograms", map[string]any{
		"name": "Inativa", "category": "Cafés", "storeId": "aurora-loja-1", "origin": map[string]any{"kind": "blank"},
	}, http.StatusUnprocessableEntity, "INVALID_DRAFT_STORE")

	created := planDecode[PlanogramDraft](t, c.planCall(http.MethodPost, "/api/planograms", fields, http.StatusCreated))
	document := created.Document
	assert.Empty(t, document.Placements)
	assert.Equal(t, defaultDraftDimensions, document.Equipment.Geometry.Dimensions)
	require.Len(t, document.Equipment.Geometry.Modules, 1)
	assert.Equal(t, "Módulo 1", document.Equipment.Geometry.Modules[0].Name)
	assert.Equal(t, 1300.0, document.Equipment.Geometry.Modules[0].Width)
	assert.Len(t, document.Equipment.Geometry.Modules[0].Shelves, 5)

	modules := []FixtureModule{{
		ID: "m1", Name: "Módulo 1", X: 0, Width: 1000, Height: 1800, Depth: 450,
		Shelves: []FixtureShelf{{ID: "p1", Name: "Prateleira 1", Width: 1000, Depth: 400, Thickness: 20, Elevation: 300}},
	}}
	dims := Dimensions{Width: 1000, Height: 1800, Depth: 450}
	placements := []any{map[string]any{
		"id": "exposicao", "productId": "horizonte-produto-201", "shelfId": "p1", "rotation": 0, "x": 0,
		"facings": 1, "rows": 1, "stacks": 1,
	}}
	path := "/api/planograms/" + created.Planogram.ID + "/draft"
	savedRaw := c.planCall(http.MethodPut, path, map[string]any{
		"revision": document.Revision, "geometry": map[string]any{"dimensions": dims, "modules": modules}, "placements": placements,
	}, http.StatusOK)
	saved := planDecode[PlanogramDraft](t, savedRaw)
	assert.Equal(t, modules, saved.Document.Equipment.Geometry.Modules)
	assert.Equal(t, "Café torrado e moído 250 g", saved.Document.Placements[0].Product.Name)

	c.planFails(http.MethodPut, path, map[string]any{
		"revision": saved.Document.Revision, "placements": placements,
		"geometry": map[string]any{"dimensions": dims, "modules": []any{}},
	}, http.StatusUnprocessableEntity, "INVALID_DRAFT_LAYOUT")
	overlapping := modules[0]
	overlapping.Shelves = append(overlapping.Shelves, FixtureShelf{ID: "p2", Name: "Prateleira 2", Width: 1000, Depth: 400, Thickness: 20, Elevation: 310})
	c.planFails(http.MethodPut, path, map[string]any{
		"revision": saved.Document.Revision, "placements": placements,
		"geometry": map[string]any{"dimensions": dims, "modules": []FixtureModule{overlapping}},
	}, http.StatusUnprocessableEntity, "INVALID_DRAFT_GEOMETRY")
	c.planFails(http.MethodPut, path, map[string]any{
		"revision": saved.Document.Revision,
		"placements": []any{map[string]any{
			// Cola zero 2 L: inativo e sem dimensões na demonstração.
			"id": "outra", "productId": "horizonte-produto-133", "shelfId": "p1", "rotation": 0, "x": 200,
			"facings": 1, "rows": 1, "stacks": 1,
		}},
	}, http.StatusUnprocessableEntity, "PRODUCT_UNAVAILABLE")
	assert.Equal(t, planJSON(t, savedRaw), planJSON(t, c.planCall(http.MethodGet, path, nil, http.StatusOK)))
}

func TestPlanning_DuplicaEExcluiRespeitandoLojaERevisao(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	sourceRaw := c.planCall(http.MethodGet, "/api/planograms/"+planEditable+"/draft", nil, http.StatusOK)
	source := planDecode[PlanogramDraft](t, sourceRaw)
	input := map[string]any{"name": "Cópia de Cafés", "revision": source.Document.Revision}
	duplicate := "/api/planograms/" + planEditable + "/duplicate"

	c.planFails(http.MethodPost, duplicate+"?storeId="+planOther, input, http.StatusNotFound, "DRAFT_NOT_FOUND")
	c.planFails(http.MethodPost, duplicate, map[string]any{"name": "Cópia", "revision": source.Document.Revision + 1}, http.StatusConflict, "STALE_DRAFT")
	c.planFails(http.MethodPost, duplicate, map[string]any{"name": "  ", "revision": source.Document.Revision}, http.StatusUnprocessableEntity, "INVALID_DRAFT")
	c.planFails(http.MethodPost, duplicate, map[string]any{"name": "Cópia"}, http.StatusUnprocessableEntity, "INVALID_DRAFT")

	copied := planDecode[PlanogramDraft](t, c.planCall(http.MethodPost, duplicate, input, http.StatusCreated))
	assert.Equal(t, "Cópia de Cafés", copied.Planogram.Name)
	assert.Equal(t, []string{planStore}, copied.Planogram.StoreIDs)
	assert.Equal(t, "draft", copied.Planogram.Status)
	assert.Equal(t, 1, copied.Planogram.Version)
	assert.Equal(t, "Cafés", copied.Planogram.Category)
	assert.Equal(t, source.Document.Placements[0].Product, copied.Document.Placements[0].Product)
	assert.NotEqual(t, source.Document.Placements[0].ID, copied.Document.Placements[0].ID)
	assert.Equal(t, &DraftSource{Kind: "copy", StoreID: planStore, PlanogramID: planEditable, Revision: 1}, copied.Document.Source)

	remove := func(revision string) string {
		return "/api/planograms/" + copied.Planogram.ID + "?revision=" + url.QueryEscape(revision)
	}
	c.planFails(http.MethodDelete, "/api/planograms/"+copied.Planogram.ID, nil, http.StatusUnprocessableEntity, "INVALID_DRAFT")
	c.planFails(http.MethodDelete, remove(fmt.Sprint(copied.Document.Revision+1)), nil, http.StatusConflict, "STALE_DRAFT")
	c.planCall(http.MethodDelete, remove(" 1 "), nil, http.StatusNoContent)
	c.planFails(http.MethodGet, "/api/planograms/"+copied.Planogram.ID+"/draft", nil, http.StatusNotFound, "DRAFT_NOT_FOUND")
	c.planFails(http.MethodGet, "/api/planograms/"+copied.Planogram.ID, nil, http.StatusNotFound, "NOT_FOUND")
	assert.Equal(t, planJSON(t, sourceRaw), planJSON(t, c.planCall(http.MethodGet, "/api/planograms/"+planEditable+"/draft", nil, http.StatusOK)))

	next := planDecode[PlanogramDraft](t, c.planCall(http.MethodPost, duplicate, input, http.StatusCreated))
	assert.NotEqual(t, copied.Planogram.Code, next.Planogram.Code, "o código da cópia excluída não volta")
	assert.Equal(t, "PL-R0002", next.Planogram.Code)

	// Rascunho não pode ser reaberto; planograma sem documento não é rascunho.
	c.planFails(http.MethodPost, "/api/planograms/"+planEditable+"/reopen", map[string]any{"revision": 1}, http.StatusConflict, "DRAFT_READ_ONLY")
	c.planFails(http.MethodGet, "/api/planograms/horizonte-pl-1/draft", nil, http.StatusNotFound, "DRAFT_NOT_FOUND")
}

func TestPlanning_NumeracaoPorEmpresaVoltaComOResetDaDemonstracao(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	duplicate := map[string]any{"name": "Cópia", "revision": 1}
	assert.Equal(t, "PL-R0001", planDecode[PlanogramDraft](t, c.planCall(http.MethodPost, "/api/planograms/"+planEditable+"/duplicate", duplicate, http.StatusCreated)).Planogram.Code)
	assert.Equal(t, "PL-R0002", planDecode[PlanogramDraft](t, c.planCall(http.MethodPost, "/api/planograms/"+planEditable+"/duplicate", duplicate, http.StatusCreated)).Planogram.Code)

	// Cada empresa tem a sua numeração.
	c.planCall(http.MethodPost, "/api/auth/company", map[string]string{"companyId": "aurora"}, http.StatusOK)
	require.NoError(t, ta.DB().Exec("UPDATE memberships SET permissions = ? WHERE company_id = 'aurora'", NewJSON(RolePermissions(RoleManager))).Error)
	c.company = "aurora"
	assert.Equal(t, "PL-R0001", planDecode[PlanogramDraft](t, c.planCall(http.MethodPost, "/api/planograms/aurora-planograma-edicao/duplicate", duplicate, http.StatusCreated)).Planogram.Code)

	// POST /api/_dev/reset usa ResetDemo: o TRUNCATE em cascata zera o contador.
	require.NoError(t, ta.ResetDemo(t.Context()))
	c = ta.login(t, "mariana@demo.prateleira.test")
	assert.Equal(t, "PL-R0001", planDecode[PlanogramDraft](t, c.planCall(http.MethodPost, "/api/planograms/"+planEditable+"/duplicate", duplicate, http.StatusCreated)).Planogram.Code)
}

func TestPlanning_ReabreAprovadoEBloqueiaPublicado(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	reopened := planDecode[PlanogramDraft](t, c.planCall(http.MethodPost, "/api/planograms/"+planReference+"/reopen",
		map[string]any{"revision": 1}, http.StatusOK))
	assert.Equal(t, "draft", reopened.Planogram.Status)
	assert.Equal(t, 2, reopened.Planogram.Version)
	assert.Equal(t, 2, reopened.Document.Revision)
	assert.Equal(t, "PL-REF-01", reopened.Planogram.Code)

	// Um planograma publicado não pode ser excluído, mesmo com documento.
	require.NoError(t, ta.DB().Exec(`INSERT INTO publications (id, company_id, planogram_id, planogram, version, owner, store_ids,
		published_at, due_at, status) VALUES ('pub-teste', 'horizonte', ?, 'Referência', 2, 'Mariana Costa', '[]', now(), now(), 'active')`,
		planReference).Error)
	c.planFails(http.MethodDelete, "/api/planograms/"+planReference+"?revision=2", nil, http.StatusConflict, "DRAFT_READ_ONLY")
	c.planCall(http.MethodDelete, "/api/planograms/"+planEditable+"?revision=1", nil, http.StatusNoContent)
}

func TestPlanning_GravaQuarentaEUmaGondolasComAreaCalculada(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	source := c.planDraft(planEditable)
	model := source.Document.Equipment.Geometry.Modules[0]
	modules := make([]FixtureModule, 41)
	for i := range modules {
		modules[i] = model
		modules[i].ID = fmt.Sprintf("module-%d", i)
		modules[i].X = float64(i) * model.Width
		modules[i].Shelves = make([]FixtureShelf, len(model.Shelves))
		for j, shelf := range model.Shelves {
			shelf.ID = fmt.Sprintf("%s-%d", shelf.ID, i)
			modules[i].Shelves[j] = shelf
		}
	}
	geometry := map[string]any{"dimensions": draftBounds(modules), "modules": modules}
	result := planDecode[PlanogramDraft](t, c.planCall(http.MethodPut, "/api/planograms/"+planEditable+"/draft", map[string]any{
		"revision": source.Document.Revision, "geometry": geometry, "placements": []any{},
	}, http.StatusOK))
	assert.Equal(t, 53300.0, result.Document.Equipment.Geometry.Dimensions.Width)
	assert.Equal(t, modules, result.Document.Equipment.Geometry.Modules)
}

func TestProjects_CadastraFiltraEVersiona(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	project := func(change func(map[string]any)) map[string]any {
		fields := map[string]any{
			"name": "Nova exposição sazonal", "description": "Área central", "objective": "Revisar frentes",
			"owners": []string{"Mariana Costa"}, "category": "Refrigerantes", "storeIds": []string{planStore},
			"clusterIds": []string{"horizonte-urban"}, "status": "planned", "priority": "high",
			"startDate": "2026-12-16", "dueDate": "2026-12-31",
		}
		if change != nil {
			change(fields)
		}
		return fields
	}
	c.planFails(http.MethodPost, "/api/projects", project(func(f map[string]any) { f["dueDate"] = "2026-12-01" }), http.StatusUnprocessableEntity, "INVALID_PROJECT_DATES")
	c.planFails(http.MethodPost, "/api/projects", project(func(f map[string]any) { f["storeIds"] = []string{"aurora-loja-1"} }), http.StatusUnprocessableEntity, "INVALID_PROJECT_REFERENCES")
	c.planFails(http.MethodPost, "/api/projects", project(func(f map[string]any) { f["owners"] = []string{"Lucas Ribeiro"} }), http.StatusUnprocessableEntity, "INVALID_PROJECT_REFERENCES")
	c.planFails(http.MethodPost, "/api/projects", project(func(f map[string]any) { f["category"] = "refrigerantes" }), http.StatusUnprocessableEntity, "INVALID_PROJECT_REFERENCES")
	c.planFails(http.MethodPost, "/api/projects", project(func(f map[string]any) { f["clusterIds"] = []string{"aurora-urban"} }), http.StatusUnprocessableEntity, "INVALID_PROJECT_REFERENCES")
	c.planFails(http.MethodPost, "/api/projects", project(func(f map[string]any) { f["name"] = " " }), http.StatusUnprocessableEntity, "INVALID_PROJECT")
	c.planFails(http.MethodPost, "/api/projects", project(func(f map[string]any) { f["name"] = "REVISAO DE EXPOSICAO" }), http.StatusConflict, "DUPLICATE_PROJECT")

	savedRaw := c.planCall(http.MethodPost, "/api/projects", project(func(f map[string]any) {
		f["storeIds"] = []string{planStore, planStore}
	}), http.StatusCreated)
	saved := planDecode[Project](t, savedRaw)
	assert.Equal(t, 1, saved.Revision)
	assert.Equal(t, []string{planStore}, saved.StoreIDs, "lojas repetidas viram uma")

	list := planDecode[Page[json.RawMessage]](t, c.planCall(http.MethodGet, "/api/projects?page=1&pageSize=10&search=exposicao%20sazonal", nil, http.StatusOK))
	require.Len(t, list.Items, 1)
	assert.Equal(t, planJSON(t, savedRaw), planJSON(t, list.Items[0]))
	list = planDecode[Page[json.RawMessage]](t, c.planCall(http.MethodGet, "/api/projects?search=mariana", nil, http.StatusOK))
	assert.EqualValues(t, 2, list.Total, "a busca inclui os responsáveis")
	list = planDecode[Page[json.RawMessage]](t, c.planCall(http.MethodGet, "/api/projects?status=planned", nil, http.StatusOK))
	assert.EqualValues(t, 1, list.Total)
	list = planDecode[Page[json.RawMessage]](t, c.planCall(http.MethodGet, "/api/projects?storeId="+planOther, nil, http.StatusOK))
	assert.EqualValues(t, 1, list.Total, "só o projeto de demonstração tem a loja 2")

	c.planFails(http.MethodGet, "/api/projects/"+saved.ID+"?storeId="+planOther, nil, http.StatusNotFound, "PROJECT_NOT_FOUND")
	assert.Equal(t, planJSON(t, savedRaw), planJSON(t, c.planCall(http.MethodGet, "/api/projects/"+saved.ID, nil, http.StatusOK)))

	update := project(func(f map[string]any) { f["status"] = "in_progress"; f["revision"] = saved.Revision })
	changed := planDecode[Project](t, c.planCall(http.MethodPatch, "/api/projects/"+saved.ID, update, http.StatusOK))
	assert.Equal(t, 2, changed.Revision)
	assert.Equal(t, "in_progress", changed.Status)
	c.planFails(http.MethodPatch, "/api/projects/"+saved.ID, update, http.StatusConflict, "STALE_PROJECT")
	c.planFails(http.MethodPatch, "/api/projects/"+saved.ID, project(nil), http.StatusUnprocessableEntity, "INVALID_PROJECT")
	c.planFails(http.MethodPatch, "/api/projects/inexistente", update, http.StatusNotFound, "PROJECT_NOT_FOUND")
}

func TestPlanning_AlocacaoAtivaConservaAGeometriaOriginal(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	draft := planAssignmentDraft(t, c, true)
	assert.Equal(t, planProject, *draft.Planogram.ProjectID)
	assert.Equal(t, "in_progress", draft.ProjectStatus)
	assert.Equal(t, "Refrigerantes", draft.Planogram.Category, "categoria do projeto")
	equipment := draft.Document.Equipment
	assert.Equal(t, "horizonte-equipamento-2", equipment.FixtureID)
	assert.Equal(t, planAssignment, equipment.AssignmentID)
	assert.Equal(t, "Gôndola de parede", equipment.Name)
	assert.Equal(t, "Corredor 1", equipment.Aisle)
	assert.Equal(t, "P-01", equipment.Position)
	assert.Equal(t, "horizonte-demo-geometry-1", equipment.Geometry.Revision)

	create := map[string]any{"name": "Outro rascunho", "projectId": planProject, "storeId": planStore, "assignmentId": planAssignment}
	with := func(key string, value any) map[string]any {
		out := map[string]any{}
		for k, v := range create {
			out[k] = v
		}
		out[key] = value
		return out
	}
	c.planFails(http.MethodPost, "/api/planograms", with("assignmentId", "horizonte-loja-1-eq-2"), http.StatusUnprocessableEntity, "INVALID_DRAFT_EQUIPMENT")
	c.planFails(http.MethodPost, "/api/planograms", with("storeId", planOther), http.StatusUnprocessableEntity, "INVALID_DRAFT_EQUIPMENT")
	c.planFails(http.MethodPost, "/api/planograms?storeId="+planOther, create, http.StatusUnprocessableEntity, "INVALID_DRAFT_STORE")
	c.planFails(http.MethodPost, "/api/planograms", with("storeId", "horizonte-loja-3"), http.StatusUnprocessableEntity, "INVALID_DRAFT_STORE")
	c.planFails(http.MethodPost, "/api/planograms", with("projectId", "inexistente"), http.StatusNotFound, "PROJECT_NOT_FOUND")

	listed := planDecode[Page[json.RawMessage]](t, c.planCall(http.MethodGet, "/api/planograms?page=1&pageSize=10&projectId="+planProject, nil, http.StatusOK))
	require.Len(t, listed.Items, 1)
	created := planDecode[map[string]json.RawMessage](t, c.planCall(http.MethodGet, "/api/planograms/"+draft.Planogram.ID+"/draft", nil, http.StatusOK))
	assert.Equal(t, planJSON(t, created["planogram"]), planJSON(t, listed.Items[0]))

	// O modelo muda depois; o documento guarda a geometria da criação.
	var fixture fixtureRow
	require.NoError(t, ta.DB().Where("id = ?", equipment.FixtureID).Take(&fixture).Error)
	renamed := draftCloneModules(fixture.Modules.V)
	for i := range renamed {
		renamed[i].Name = "Módulo renovado"
	}
	require.NoError(t, ta.DB().Exec("UPDATE fixtures SET modules = ?, geometry_revision = 'nova' WHERE id = ?", NewJSON(renamed), fixture.ID).Error)
	original := draft.Document.Equipment.Geometry
	assert.Equal(t, original, c.planDraft(draft.Planogram.ID).Document.Equipment.Geometry)

	modules := draftCloneModules(original.Modules)
	modules[0].Name = "Gôndola da exposição"
	updated := planDecode[PlanogramDraft](t, c.planCall(http.MethodPut, "/api/planograms/"+draft.Planogram.ID+"/draft", map[string]any{
		"revision": draft.Document.Revision, "placements": []any{},
		"geometry": map[string]any{"dimensions": original.Dimensions, "modules": modules},
	}, http.StatusOK))
	assert.Equal(t, planAssignment, updated.Document.Equipment.AssignmentID)
	assert.Equal(t, "Corredor 1", updated.Document.Equipment.Aisle)
	assert.Equal(t, "Gôndola da exposição", updated.Document.Equipment.Geometry.Modules[0].Name)
	require.NoError(t, ta.DB().Where("id = ?", equipment.FixtureID).Take(&fixture).Error)
	assert.Equal(t, "Módulo renovado", fixture.Modules.V[0].Name)

	current := planDecode[Project](t, c.planCall(http.MethodGet, "/api/projects/"+planProject, nil, http.StatusOK))
	projectUpdate := func(change func(map[string]any)) map[string]any {
		fields := map[string]any{
			"name": current.Name, "description": current.Description, "objective": current.Objective,
			"category": current.Category, "storeIds": current.StoreIDs, "clusterIds": current.ClusterIDs,
			"owners": current.Owners, "priority": current.Priority, "status": current.Status,
			"startDate": current.StartDate, "dueDate": current.DueDate, "revision": current.Revision,
		}
		change(fields)
		return fields
	}
	c.planFails(http.MethodPatch, "/api/projects/"+planProject, projectUpdate(func(f map[string]any) { f["storeIds"] = []string{planOther} }),
		http.StatusUnprocessableEntity, "PROJECT_STORE_IN_USE")
	c.planCall(http.MethodPatch, "/api/projects/"+planProject, projectUpdate(func(f map[string]any) { f["status"] = "archived" }), http.StatusOK)
	c.planFails(http.MethodPut, "/api/planograms/"+draft.Planogram.ID+"/draft", map[string]any{"revision": 1, "placements": []any{}},
		http.StatusUnprocessableEntity, "DRAFT_READ_ONLY")
	c.planFails(http.MethodPost, "/api/planograms", create, http.StatusUnprocessableEntity, "PROJECT_ARCHIVED")
	assert.Equal(t, "archived", c.planDraft(draft.Planogram.ID).ProjectStatus)
}

func TestPlanning_SalvaExposicoesComRevisaoEMedidasRegistradas(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	draft := planAssignmentDraft(t, c, true)
	var product productRow
	require.NoError(t, ta.DB().Where("id = ?", "horizonte-produto-101").Take(&product).Error)
	shelf := draft.Document.Equipment.Geometry.Modules[0].Shelves[0]
	fields := map[string]any{
		"id": "placement-a", "productId": product.ID, "shelfId": shelf.ID, "x": 0, "rotation": 0,
		"facings": 2, "rows": 1, "stacks": 1,
	}
	moved := func(changes map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range fields {
			out[k] = v
		}
		for k, v := range changes {
			out[k] = v
		}
		return out
	}
	path := "/api/planograms/" + draft.Planogram.ID + "/draft"
	c.planFails(http.MethodPut, path, map[string]any{"revision": 1, "placements": []any{fields, moved(map[string]any{"id": "placement-b", "x": 1})}},
		http.StatusUnprocessableEntity, "INVALID_DRAFT_LAYOUT")
	first := planDecode[PlanogramDraft](t, c.planCall(http.MethodPut, path, map[string]any{"revision": 1, "placements": []any{fields}}, http.StatusOK))
	assert.Equal(t, Dimensions{Width: *product.Width, Height: *product.Height, Depth: *product.Depth}, first.Document.Placements[0].Product.Dimensions)
	assert.Equal(t, PlacementProduct{SKU: product.SKU, Name: product.Name, Dimensions: first.Document.Placements[0].Product.Dimensions},
		first.Document.Placements[0].Product)
	c.planFails(http.MethodPut, path, map[string]any{"revision": 1, "placements": []any{}}, http.StatusConflict, "STALE_DRAFT")

	// O cadastro muda (inativo e com outras medidas); a exposição gravada conserva
	// as medidas registradas, inclusive na cópia indicada por copiedFrom.
	require.NoError(t, ta.DB().Exec("UPDATE products SET active = false, width = 900, height = 900, depth = 900 WHERE id = ?", product.ID).Error)
	secondRaw := c.planCall(http.MethodPut, path, map[string]any{"revision": 2, "placements": []any{
		moved(map[string]any{"x": 10}),
		moved(map[string]any{"id": "placement-c", "x": 200, "copiedFrom": "placement-a"}),
	}}, http.StatusOK)
	second := planDecode[PlanogramDraft](t, secondRaw)
	assert.Equal(t, first.Document.Placements[0].Product, second.Document.Placements[0].Product)
	assert.Equal(t, first.Document.Placements[0].Product, second.Document.Placements[1].Product)
	assert.Equal(t, 3, second.Document.Revision)
	assert.Equal(t, planJSON(t, secondRaw), planJSON(t, c.planCall(http.MethodGet, path, nil, http.StatusOK)))
	// Uma exposição nova do produto inativo é recusada.
	c.planFails(http.MethodPut, path, map[string]any{"revision": 3, "placements": []any{moved(map[string]any{"id": "placement-d"})}},
		http.StatusUnprocessableEntity, "PRODUCT_UNAVAILABLE")
}

func TestPlanning_EscopoDeLojaEPermissoes(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	draft := planAssignmentDraft(t, c, true)
	c.planFails(http.MethodGet, "/api/planograms/"+draft.Planogram.ID+"/draft?storeId="+planOther, nil, http.StatusNotFound, "DRAFT_NOT_FOUND")

	c.planCall(http.MethodPost, "/api/auth/company", map[string]string{"companyId": "aurora"}, http.StatusOK)
	c.company = "aurora"
	c.planFails(http.MethodGet, "/api/projects?page=1&pageSize=10", nil, http.StatusForbidden, "FORBIDDEN")
	c.planFails(http.MethodPut, "/api/planograms/"+draft.Planogram.ID+"/draft", map[string]any{"revision": 1, "placements": []any{}}, http.StatusForbidden, "FORBIDDEN")
	c.company = "horizonte"
	c.planFails(http.MethodGet, "/api/projects/"+planProject, nil, http.StatusForbidden, "FORBIDDEN")

	// O planogramador não tem PROJECT_VIEW: não vincula projeto nem abre rascunho
	// de projeto, mas usa a alocação e o modelo vazio.
	planner := ta.login(t, "planogramador@demo.prateleira.test")
	planner.planFails(http.MethodPost, "/api/planograms", map[string]any{
		"name": "Com projeto", "storeId": planStore, "projectId": planProject, "assignmentId": planAssignment,
	}, http.StatusForbidden, "FORBIDDEN")
	planner.planFails(http.MethodGet, "/api/planograms/"+draft.Planogram.ID+"/draft", nil, http.StatusForbidden, "FORBIDDEN")
	planner.planFails(http.MethodGet, "/api/projects", nil, http.StatusForbidden, "FORBIDDEN")
	own := planAssignmentDraft(t, planner, false)
	assert.Equal(t, "Planogramador Demo", own.Planogram.Owner)
	assert.Nil(t, own.Planogram.ProjectID)

	// A aprovadora não cria nem edita rascunhos.
	approver := ta.login(t, "aprovador@demo.prateleira.test")
	approver.planFails(http.MethodGet, "/api/planograms/"+own.Planogram.ID+"/draft", nil, http.StatusForbidden, "FORBIDDEN")
	approver.planFails(http.MethodGet, "/api/planogram-categories", nil, http.StatusForbidden, "FORBIDDEN")

	// Referências: projeto só aparece para quem vê projetos.
	c.planCall(http.MethodPost, "/api/auth/company", map[string]string{"companyId": "horizonte"}, http.StatusOK)
	require.NoError(t, ta.DB().Exec("UPDATE planograms SET project_id = ? WHERE id = ?", planProject, planReference).Error)
	path := "/api/stores/" + planOther + "/planogram-references?category=Refrigerantes"
	assert.EqualValues(t, 1, planDecode[Page[PlanogramReference]](t, c.planCall(http.MethodGet, path, nil, http.StatusOK)).Total)
	assert.EqualValues(t, 0, planDecode[Page[PlanogramReference]](t, planner.planCall(http.MethodGet, path, nil, http.StatusOK)).Total)
}
