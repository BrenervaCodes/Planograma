//go:build integration

package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Casos de src/tests/approvals.test.ts contra a API real.

func TestApprovals_EnviaDevolveReenviaEAprovaComHistorico(t *testing.T) {
	ta := newTestAPI(t)
	planner := ta.login(t, "planogramador@demo.prateleira.test")
	created := planAssignmentDraft(t, planner, false)
	planogram, document := created.Planogram, created.Document
	assert.True(t, planogram.HasDocument)
	assert.Equal(t, "Planogramador Demo", planogram.Owner)
	assert.Nil(t, planogram.ProjectID)

	placement := map[string]any{
		"id": "fronts", "shelfId": document.Equipment.Geometry.Modules[0].Shelves[0].ID,
		"productId": "horizonte-produto-101", "x": 0, "rotation": 0, "facings": 1, "rows": 1, "stacks": 1,
	}
	draftPath := "/api/planograms/" + planogram.ID + "/draft"
	savedRaw := planner.planCall(http.MethodPut, draftPath, map[string]any{"revision": document.Revision, "placements": []any{placement}}, http.StatusOK)
	saved := planDecode[PlanogramDraft](t, savedRaw)
	submitPath := "/api/planograms/" + planogram.ID + "/approvals"
	submittedRaw := planner.planCall(http.MethodPost, submitPath, map[string]any{"revision": saved.Document.Revision}, http.StatusCreated)
	submitted := planDecode[Approval](t, submittedRaw)
	assert.Equal(t, "pending", submitted.Status)
	assert.Equal(t, "Planogramador Demo", submitted.SubmittedBy)
	assert.Equal(t, saved.Document.Revision, submitted.DraftRevision)
	assert.Equal(t, "Horizonte Paulista", submitted.StoreName)
	assert.Nil(t, submitted.DecidedBy)
	assert.Nil(t, submitted.DecidedAt)

	review := planner.planDraft(planogram.ID)
	assert.Equal(t, "review", review.Planogram.Status)
	assert.Equal(t, &LatestApproval{ID: submitted.ID, Status: "pending", Comment: ""}, review.Planogram.LatestApproval)
	assert.Equal(t, saved.Document.Revision+1, review.Document.Revision, "o envio avança a revisão")

	planner.planFails(http.MethodDelete, fmt.Sprintf("/api/planograms/%s?revision=%d", planogram.ID, saved.Document.Revision+1), nil,
		http.StatusConflict, "DRAFT_READ_ONLY")
	planner.planFails(http.MethodGet, "/api/approvals?status=pending", nil, http.StatusForbidden, "FORBIDDEN")
	planner.planFails(http.MethodPut, draftPath, map[string]any{"revision": saved.Document.Revision + 1, "placements": []any{}},
		http.StatusUnprocessableEntity, "DRAFT_READ_ONLY")
	planner.planFails(http.MethodPost, submitPath, map[string]any{"revision": saved.Document.Revision + 1}, http.StatusConflict, "DRAFT_READ_ONLY")

	reviewer := ta.login(t, "aprovador@demo.prateleira.test")
	pending := planDecode[Page[json.RawMessage]](t, reviewer.planCall(http.MethodGet, "/api/approvals?status=pending&page=1&pageSize=10", nil, http.StatusOK))
	require.Len(t, pending.Items, 1)
	assert.Equal(t, planJSON(t, submittedRaw), planJSON(t, pending.Items[0]))
	reviewer.planFails(http.MethodGet, "/api/approvals/"+submitted.ID+"?storeId=horizonte-loja-2", nil, http.StatusNotFound, "APPROVAL_NOT_FOUND")
	detail := planDecode[map[string]json.RawMessage](t, reviewer.planCall(http.MethodGet, "/api/approvals/"+submitted.ID, nil, http.StatusOK))
	savedDocument := planDecode[map[string]json.RawMessage](t, savedRaw)["document"]
	assert.Equal(t, planJSON(t, savedDocument), planJSON(t, detail["document"]))

	decide := "/api/approvals/" + submitted.ID
	reviewer.planFails(http.MethodPatch, decide, map[string]any{"decision": "returned", "comment": " "}, http.StatusUnprocessableEntity, "INVALID_DECISION")
	reviewer.planFails(http.MethodPatch, decide, map[string]any{"decision": "approved"}, http.StatusUnprocessableEntity, "INVALID_DECISION")
	reviewer.planFails(http.MethodPatch, decide, map[string]any{"decision": "maybe", "comment": "x"}, http.StatusUnprocessableEntity, "INVALID_DECISION")
	reviewer.planFails(http.MethodPatch, "/api/approvals/inexistente", map[string]any{"decision": "approved", "comment": ""}, http.StatusNotFound, "APPROVAL_NOT_FOUND")
	returned := planDecode[ApprovalDetail](t, reviewer.planCall(http.MethodPatch, decide,
		map[string]any{"decision": "returned", "comment": "  Use duas frentes. "}, http.StatusOK))
	assert.Equal(t, "returned", returned.Status)
	assert.Equal(t, "Use duas frentes.", returned.Comment)
	assert.Equal(t, "Aprovadora Demo", *returned.DecidedBy)
	reviewer.planFails(http.MethodPatch, decide, map[string]any{"decision": "approved", "comment": ""}, http.StatusConflict, "APPROVAL_CLOSED")

	reopened := planner.planDraft(planogram.ID)
	assert.Equal(t, "draft", reopened.Planogram.Status)
	assert.Equal(t, &LatestApproval{ID: submitted.ID, Status: "returned", Comment: "Use duas frentes."}, reopened.Planogram.LatestApproval)
	planner.planFails(http.MethodPut, draftPath, map[string]any{"revision": saved.Document.Revision, "placements": []any{placement}},
		http.StatusConflict, "STALE_DRAFT")
	placement["facings"] = 2
	amended := planDecode[PlanogramDraft](t, planner.planCall(http.MethodPut, draftPath,
		map[string]any{"revision": reopened.Document.Revision, "placements": []any{placement}}, http.StatusOK))
	resubmitted := planDecode[Approval](t, planner.planCall(http.MethodPost, submitPath, map[string]any{"revision": amended.Document.Revision}, http.StatusCreated))
	assert.NotEqual(t, submitted.ID, resubmitted.ID)

	approved := planDecode[ApprovalDetail](t, reviewer.planCall(http.MethodPatch, "/api/approvals/"+resubmitted.ID,
		map[string]any{"decision": "approved", "comment": ""}, http.StatusOK))
	assert.Equal(t, "Aprovadora Demo", *approved.DecidedBy)
	assert.Equal(t, 2, approved.Document.Placements[0].Facings)
	first := planDecode[ApprovalDetail](t, reviewer.planCall(http.MethodGet, "/api/approvals/"+submitted.ID, nil, http.StatusOK))
	assert.Equal(t, 1, first.Document.Placements[0].Facings, "cada envio conserva a disposição enviada")

	completed := planDecode[Page[Approval]](t, reviewer.planCall(http.MethodGet, "/api/approvals?status=completed", nil, http.StatusOK))
	statuses := make([]string, len(completed.Items))
	for i, item := range completed.Items {
		statuses[i] = item.Status
	}
	assert.Equal(t, []string{"approved", "returned"}, statuses)
	assert.EqualValues(t, 0, planDecode[Page[Approval]](t, reviewer.planCall(http.MethodGet, "/api/approvals?status=pending", nil, http.StatusOK)).Total)
	assert.EqualValues(t, 0, planDecode[Page[Approval]](t, reviewer.planCall(http.MethodGet, "/api/approvals", nil, http.StatusOK)).Total,
		"status ausente lista as pendentes")
	assert.Equal(t, "approved", planDecode[Planogram](t, reviewer.planCall(http.MethodGet, "/api/planograms/"+planogram.ID, nil, http.StatusOK)).Status)

	finishedRaw := reviewer.planCall(http.MethodGet, "/api/approvals/"+resubmitted.ID, nil, http.StatusOK)
	finished := planDecode[ApprovalDetail](t, finishedRaw)
	reviewer.planFails(http.MethodDelete, fmt.Sprintf("/api/planograms/%s?revision=%d", planogram.ID, finished.DraftRevision+2), nil,
		http.StatusForbidden, "FORBIDDEN")
	reopenedApproved := planDecode[PlanogramDraft](t, planner.planCall(http.MethodPost, "/api/planograms/"+planogram.ID+"/reopen",
		map[string]any{"revision": finished.DraftRevision + 2}, http.StatusOK))
	assert.Equal(t, planogram.ID, reopenedApproved.Planogram.ID)
	assert.Equal(t, "draft", reopenedApproved.Planogram.Status)
	assert.Equal(t, 2, reopenedApproved.Planogram.Version)
	assert.Equal(t, "approved", reopenedApproved.Planogram.LatestApproval.Status, "a última decisão fica no resumo")
	planner.planCall(http.MethodDelete, fmt.Sprintf("/api/planograms/%s?revision=%d", planogram.ID, reopenedApproved.Document.Revision), nil, http.StatusNoContent)
	planner.planFails(http.MethodGet, "/api/planograms/"+planogram.ID, nil, http.StatusNotFound, "NOT_FOUND")
	assert.Equal(t, planJSON(t, finishedRaw), planJSON(t, reviewer.planCall(http.MethodGet, "/api/approvals/"+resubmitted.ID, nil, http.StatusOK)),
		"o histórico sobrevive à exclusão do planograma")
	completed = planDecode[Page[Approval]](t, reviewer.planCall(http.MethodGet, "/api/approvals?status=completed", nil, http.StatusOK))
	assert.EqualValues(t, 2, completed.Total)
}

func TestApprovals_RejeitaRascunhoVazioRevisaoDivergenteEPerfilDeAprovacao(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	created := planAssignmentDraft(t, c, false)
	path := "/api/planograms/" + created.Planogram.ID + "/approvals"
	c.planFails(http.MethodPost, path, map[string]any{"revision": created.Document.Revision + 1}, http.StatusConflict, "STALE_DRAFT")
	c.planFails(http.MethodPost, path, map[string]any{"revision": created.Document.Revision}, http.StatusUnprocessableEntity, "EMPTY_DRAFT")
	c.planFails(http.MethodPost, path, map[string]any{"revision": "1"}, http.StatusUnprocessableEntity, "INVALID_APPROVAL")
	c.planFails(http.MethodPost, path, []byte("x"), http.StatusUnprocessableEntity, "INVALID_APPROVAL")
	c.planFails(http.MethodPost, "/api/planograms/horizonte-pl-1/approvals", map[string]any{"revision": 1}, http.StatusNotFound, "APPROVAL_NOT_FOUND")
	c.planFails(http.MethodPost, path+"?storeId=horizonte-loja-2", map[string]any{"revision": 1}, http.StatusNotFound, "APPROVAL_NOT_FOUND")

	reviewer := ta.login(t, "aprovador@demo.prateleira.test")
	reviewer.planFails(http.MethodPost, path, map[string]any{"revision": created.Document.Revision}, http.StatusForbidden, "FORBIDDEN")
	reviewer.planFails(http.MethodGet, "/api/approvals?status=all", nil, http.StatusUnprocessableEntity, "INVALID_APPROVAL_QUEUE")
	reviewer.planFails(http.MethodGet, "/api/approvals?status=", nil, http.StatusUnprocessableEntity, "INVALID_APPROVAL_QUEUE")

	// Disposição inválida gravada por fora (ex.: produto que encolheu a prateleira)
	// é recusada no envio.
	shelf := created.Document.Equipment.Geometry.Modules[0].Shelves[0]
	document := created.Document
	document.Placements = []Placement{{
		ID: "grande", ProductID: "horizonte-produto-101", ShelfID: shelf.ID, Rotation: 0, Facings: 1, Rows: 1, Stacks: 1,
		Product: PlacementProduct{SKU: "x", Name: "Caixa enorme", Dimensions: Dimensions{Width: 5000, Height: 10, Depth: 10}},
	}}
	data, err := json.Marshal(document)
	require.NoError(t, err)
	require.NoError(t, ta.DB().Exec("UPDATE planograms SET document = ? WHERE id = ?", string(data), created.Planogram.ID).Error)
	status, body := c.do(http.MethodPost, path, map[string]any{"revision": document.Revision})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "INVALID_DRAFT_LAYOUT", errorCode(t, body))
	assert.Contains(t, string(body), "Caixa enorme ultrapassa a largura da prateleira.")
}

func TestApprovals_FilaComBuscaSelecaoDeLojasEProjeto(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	submit := func(name, store string, project bool) Approval {
		body := map[string]any{"name": name, "storeId": store, "category": "Cafés", "origin": map[string]any{"kind": "blank"}}
		if project {
			body["projectId"] = planProject
			body["category"] = "Refrigerantes"
		}
		created := planDecode[PlanogramDraft](t, c.planCall(http.MethodPost, "/api/planograms", body, http.StatusCreated))
		shelf := created.Document.Equipment.Geometry.Modules[0].Shelves[0]
		saved := planDecode[PlanogramDraft](t, c.planCall(http.MethodPut, "/api/planograms/"+created.Planogram.ID+"/draft", map[string]any{
			"revision": 1, "placements": []any{map[string]any{
				"id": "e1", "productId": "horizonte-produto-201", "shelfId": shelf.ID, "x": 0, "rotation": 0,
				"facings": 1, "rows": 1, "stacks": 1,
			}},
		}, http.StatusOK))
		return planDecode[Approval](t, c.planCall(http.MethodPost, "/api/planograms/"+created.Planogram.ID+"/approvals",
			map[string]any{"revision": saved.Document.Revision}, http.StatusCreated))
	}
	first := submit("Cafés da entrada", planStore, false)
	second := submit("Cafés do corredor", planOther, true)

	list := func(c *client, query string) []string {
		page := planDecode[Page[Approval]](t, c.planCall(http.MethodGet, "/api/approvals?"+query, nil, http.StatusOK))
		ids := make([]string, len(page.Items))
		for i, item := range page.Items {
			ids[i] = item.ID
		}
		return ids
	}
	assert.Equal(t, []string{second.ID, first.ID}, list(c, "status=pending"), "mais recente primeiro")
	assert.Equal(t, []string{first.ID}, list(c, "status=pending&search=entrada"))
	assert.Equal(t, []string{second.ID}, list(c, "status=pending&search=VILA%20MADALENA"), "busca pelo nome da loja, sem acento e caixa")
	assert.Equal(t, []string{first.ID}, list(c, "status=pending&storeId="+planStore))
	assert.Equal(t, []string{first.ID}, list(c, "search="+first.Code))

	// A aprovadora não vê projetos, mas decide o rascunho vinculado a um.
	reviewer := ta.login(t, "aprovador@demo.prateleira.test")
	decided := planDecode[ApprovalDetail](t, reviewer.planCall(http.MethodPatch, "/api/approvals/"+second.ID,
		map[string]any{"decision": "approved", "comment": "Ok"}, http.StatusOK))
	assert.Equal(t, "approved", decided.Status)
	reviewer.planCall(http.MethodPatch, "/api/approvals/"+first.ID, map[string]any{"decision": "returned", "comment": "Ajuste"}, http.StatusOK)
	assert.Equal(t, []string{first.ID, second.ID}, list(reviewer, "status=completed"), "concluídas pela data da decisão")
	assert.Equal(t, []string{second.ID}, list(reviewer, "status=completed&storeId="+planOther))
}
