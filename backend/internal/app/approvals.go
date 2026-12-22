package app

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// approvals: aprovações. Referência: src/mocks/approval-handlers.ts e
// src/contracts/approvals.ts.
//
// A solicitação guarda a cópia do documento enviado (approvals.document) e os
// dados do planograma no envio; o histórico sobrevive à exclusão do planograma.
// Enviar e decidir mudam o status do planograma, o resumo latest_approval e
// avançam a revisão do documento, como advancePlanogram() no mock. O mock não
// registra notificações nesses fluxos.

func (a *API) approvalRoutes() []Route {
	return []Route{
		post("/planograms/{id}/approvals", draftView(PermPlanogramEdit), a.submitApproval),
		get("/approvals", approvalAccess(), a.listApprovals),
		get("/approvals/{id}", approvalAccess(), a.getApproval),
		patch("/approvals/{id}", approvalAccess(), a.decideApproval),
	}
}

func approvalAccess() []string { return append([]string{}, approvalPermissions...) }

type approvalRow struct {
	ID            string
	CompanyID     string
	PlanogramID   string
	Name          string
	Code          string
	StoreID       string
	StoreName     string
	DraftRevision int
	Status        string
	SubmittedBy   string
	SubmittedAt   time.Time
	DecidedBy     *string
	DecidedAt     *time.Time
	Comment       string
	Document      JSON[json.RawMessage]
	Seq           int64 `gorm:"->"`
}

func (approvalRow) TableName() string { return "approvals" }

// Approval é o tipo Approval do contrato.
type Approval struct {
	ID            string     `json:"id"`
	PlanogramID   string     `json:"planogramId"`
	Name          string     `json:"name"`
	Code          string     `json:"code"`
	StoreID       string     `json:"storeId"`
	StoreName     string     `json:"storeName"`
	DraftRevision int        `json:"draftRevision"`
	Status        string     `json:"status"`
	SubmittedBy   string     `json:"submittedBy"`
	SubmittedAt   time.Time  `json:"submittedAt"`
	DecidedBy     *string    `json:"decidedBy"`
	DecidedAt     *time.Time `json:"decidedAt"`
	Comment       string     `json:"comment"`
}

// ApprovalDetail inclui a disposição examinada.
type ApprovalDetail struct {
	Approval
	Document DraftDocument `json:"document"`
}

func (r approvalRow) approval() Approval {
	return Approval{
		ID: r.ID, PlanogramID: r.PlanogramID, Name: r.Name, Code: r.Code, StoreID: r.StoreID,
		StoreName: r.StoreName, DraftRevision: r.DraftRevision, Status: r.Status,
		SubmittedBy: r.SubmittedBy, SubmittedAt: r.SubmittedAt, DecidedBy: r.DecidedBy,
		DecidedAt: r.DecidedAt, Comment: r.Comment,
	}
}

func (r approvalRow) detail() (ApprovalDetail, error) {
	document, err := decodeDraftDocument(r.Document.V)
	if err != nil {
		return ApprovalDetail{}, internal("ler documento da aprovação", err)
	}
	return ApprovalDetail{Approval: r.approval(), Document: document}, nil
}

func errApprovalUnavailable() *Error {
	return errNotFound("APPROVAL_NOT_FOUND", "Aprovação indisponível no contexto selecionado.")
}

// findApproval busca a solicitação da empresa cuja loja está na seleção.
func findApproval(db *gorm.DB, scope *Scope, id string, lock bool) (*approvalRow, error) {
	q := db.Where("company_id = ? AND id = ?", scope.CompanyID, id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var rows []approvalRow
	if err := q.Limit(1).Find(&rows).Error; err != nil {
		return nil, internal("buscar aprovação", err)
	}
	if len(rows) == 0 || !scope.InStores(rows[0].StoreID) {
		return nil, nil
	}
	return &rows[0], nil
}

// advanceDraft é advancePlanogram(): novo status, resumo da solicitação e
// revisão seguinte do documento.
func advanceDraft(tx *gorm.DB, current *draftState, approval approvalRow, status string, at time.Time) error {
	document := current.document
	document.Revision++
	data, err := encodeDraftDocument(document)
	if err != nil {
		return err
	}
	latest := NewJSON(&LatestApproval{ID: approval.ID, Status: approval.Status, Comment: approval.Comment})
	if err := tx.Exec("UPDATE planograms SET status = ?, updated_at = ?, latest_approval = ?, document = ? WHERE id = ?",
		status, at, latest, data, current.row.ID).Error; err != nil {
		return internal("atualizar planograma da aprovação", err)
	}
	return nil
}

func (a *API) submitApproval(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	id := chi.URLParam(r, "id")
	const invalidMessage = "Informe a revisão salva do rascunho."
	var body draftRevisionBody
	bodyErr := decode(r, &body)

	var result Approval
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		current, err := a.loadDraft(tx, scope, id, true)
		if err != nil {
			return err
		}
		if current == nil {
			return errApprovalUnavailable()
		}
		if current.row.ProjectID != nil && !scope.Can(PermProjectView) {
			return errDraftProjectForbidden()
		}
		if bodyErr != nil {
			return invalidBody(bodyErr, "INVALID_APPROVAL", invalidMessage)
		}
		revision, ok := planningRevision(body.Revision)
		if !ok {
			return errInvalid("INVALID_APPROVAL", invalidMessage)
		}
		document := current.document
		if revision != document.Revision {
			return errConflict("STALE_DRAFT", "O rascunho mudou. Reabra o editor antes de enviar.")
		}
		if current.row.Status != "draft" || current.projectStatus() == "archived" {
			return errConflict("DRAFT_READ_ONLY", "Este planograma está disponível para consulta.")
		}
		if len(document.Placements) == 0 {
			return errInvalid("EMPTY_DRAFT", "Adicione e salve pelo menos uma exposição antes de enviar.")
		}
		if issue := draftLayoutIssue(draftShelfIndex(document.Equipment.Geometry.Modules), document.Placements); issue != "" {
			return errInvalid("INVALID_DRAFT_LAYOUT", issue)
		}
		var stores []storeRow
		if err := tx.Where("company_id = ? AND id = ?", scope.CompanyID, document.StoreID).Limit(1).Find(&stores).Error; err != nil {
			return internal("buscar loja da aprovação", err)
		}
		if len(stores) == 0 {
			return errApprovalUnavailable()
		}

		data, err := encodeDraftDocument(document)
		if err != nil {
			return err
		}
		submittedAt := a.now()
		approval := approvalRow{
			ID: newID(), CompanyID: scope.CompanyID, PlanogramID: id, Name: current.row.Name,
			Code: current.row.Code, StoreID: stores[0].ID, StoreName: stores[0].Name,
			DraftRevision: document.Revision, Status: "pending", SubmittedBy: scope.Principal.Name,
			SubmittedAt: submittedAt,
		}
		if err := tx.Exec(`INSERT INTO approvals (id, company_id, planogram_id, name, code, store_id, store_name,
				draft_revision, status, submitted_by, submitted_at, comment, document)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?)`,
			approval.ID, approval.CompanyID, approval.PlanogramID, approval.Name, approval.Code, approval.StoreID,
			approval.StoreName, approval.DraftRevision, approval.Status, approval.SubmittedBy, submittedAt, data,
		).Error; err != nil {
			return internal("registrar aprovação", err)
		}
		if err := advanceDraft(tx, current, approval, "review", submittedAt); err != nil {
			return err
		}
		var stored approvalRow
		if err := tx.Omit("document").Where("id = ?", approval.ID).Take(&stored).Error; err != nil {
			return internal("reler aprovação", err)
		}
		result = stored.approval()
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusCreated, result)
}

func (a *API) listApprovals(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	// status ausente vale pendentes; presente (mesmo vazio) precisa ser válido.
	queue := "pending"
	if values, ok := r.URL.Query()["status"]; ok {
		queue = values[0]
	}
	if queue != "pending" && queue != "completed" {
		return errInvalid("INVALID_APPROVAL_QUEUE", "Selecione pendentes ou concluídas.")
	}
	q := a.db.WithContext(ctx).Model(&approvalRow{}).Omit("document").Where("company_id = ?", scope.CompanyID)
	if len(scope.StoreIDs) > 0 {
		q = q.Where("store_id IN ?", scope.StoreIDs)
	}
	// Pendentes na ordem de envio, mais recente primeiro; concluídas pela data
	// da decisão (a ordenação estável do mock mantém a ordem de envio no empate).
	order := "seq DESC"
	if queue == "pending" {
		q = q.Where("status = 'pending'")
	} else {
		q = q.Where("status <> 'pending'")
		order = "decided_at DESC NULLS LAST, seq DESC"
	}
	q = whereSearch(q, query(r, "search"), "code", "name", "store_name", "submitted_by")
	page, err := listPage[approvalRow](q, order, pageParams(r))
	if err != nil {
		return err
	}
	items := make([]Approval, len(page.Items))
	for i, row := range page.Items {
		items[i] = row.approval()
	}
	return writeJSON(w, r, http.StatusOK, Page[Approval]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

func (a *API) getApproval(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	row, err := findApproval(a.db.WithContext(ctx), scopeFrom(ctx), chi.URLParam(r, "id"), false)
	if err != nil {
		return err
	}
	if row == nil {
		return errApprovalUnavailable()
	}
	detail, err := row.detail()
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, detail)
}

type approvalDecisionBody struct {
	Decision *string `json:"decision"`
	Comment  *string `json:"comment"`
}

func (a *API) decideApproval(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	id := chi.URLParam(r, "id")
	const invalidMessage = "Informe o motivo para devolver o planograma."
	var body approvalDecisionBody
	bodyErr := decode(r, &body)

	var result ApprovalDetail
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		entry, err := findApproval(tx, scope, id, true)
		if err != nil {
			return err
		}
		if entry == nil {
			return errApprovalUnavailable()
		}
		if bodyErr != nil {
			return invalidBody(bodyErr, "INVALID_DECISION", invalidMessage)
		}
		comment, valid := planningText(body.Comment, 0, 500)
		if !valid || body.Decision == nil || (*body.Decision != "approved" && *body.Decision != "returned") ||
			(*body.Decision == "returned" && comment == "") {
			return errInvalid("INVALID_DECISION", invalidMessage)
		}
		decision := *body.Decision

		current, err := a.loadDraft(tx, scope, entry.PlanogramID, true)
		if err != nil {
			return err
		}
		if entry.Status != "pending" || current == nil || current.row.Status != "review" ||
			current.row.LatestApproval.V == nil || current.row.LatestApproval.V.ID != id ||
			current.document.Revision != entry.DraftRevision+1 {
			return errConflict("APPROVAL_CLOSED", "A solicitação mudou. Carregue a versão atual.")
		}

		decidedAt := a.now()
		if err := tx.Exec("UPDATE approvals SET status = ?, comment = ?, decided_by = ?, decided_at = ? WHERE id = ?",
			decision, comment, scope.Principal.Name, decidedAt, id).Error; err != nil {
			return internal("registrar decisão", err)
		}
		decided := *entry
		decided.Status, decided.Comment = decision, comment
		next := "draft"
		if decision == "approved" {
			next = "approved"
		}
		if err := advanceDraft(tx, current, decided, next, decidedAt); err != nil {
			return err
		}
		var stored approvalRow
		if err := tx.Where("id = ?", id).Take(&stored).Error; err != nil {
			return internal("reler aprovação", err)
		}
		result, err = stored.detail()
		return err
	})
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, result)
}
