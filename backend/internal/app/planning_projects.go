package app

import (
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Projetos. Referência: saveProject e as rotas /projects de
// src/mocks/planning-handlers.ts.

type projectRow struct {
	ID          string
	CompanyID   string
	Name        string
	Description string
	Objective   string
	Category    string
	StoreIDs    JSON[[]string] `gorm:"column:store_ids"`
	ClusterIDs  JSON[[]string] `gorm:"column:cluster_ids"`
	Owners      JSON[[]string]
	Priority    string
	Status      string
	StartDate   string
	DueDate     string
	Revision    int
	Seq         int64 `gorm:"->"`
	UpdatedAt   time.Time
}

func (projectRow) TableName() string { return "projects" }

// Project é o tipo Project do contrato.
type Project struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Objective   string    `json:"objective"`
	Category    string    `json:"category"`
	StoreIDs    []string  `json:"storeIds"`
	ClusterIDs  []string  `json:"clusterIds"`
	Owners      []string  `json:"owners"`
	Priority    string    `json:"priority"`
	Status      string    `json:"status"`
	StartDate   string    `json:"startDate"`
	DueDate     string    `json:"dueDate"`
	Revision    int       `json:"revision"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func (r projectRow) project() Project {
	return Project{
		ID: r.ID, Name: r.Name, Description: r.Description, Objective: r.Objective, Category: r.Category,
		StoreIDs: nonNil(r.StoreIDs.V), ClusterIDs: nonNil(r.ClusterIDs.V), Owners: nonNil(r.Owners.V),
		Priority: r.Priority, Status: r.Status, StartDate: r.StartDate, DueDate: r.DueDate,
		Revision: r.Revision, UpdatedAt: r.UpdatedAt,
	}
}

func errProjectUnavailable() *Error {
	return errNotFound("PROJECT_NOT_FOUND", "Projeto indisponível no contexto selecionado.")
}

// findProject é projectInScope(): o projeto da empresa com alguma loja na
// seleção. lock trava a linha ("UPDATE" ou "SHARE"); vazio lê sem trava.
func (a *API) findProject(db *gorm.DB, scope *Scope, id, lock string) (*projectRow, error) {
	q := db.Where("company_id = ? AND id = ?", scope.CompanyID, id)
	if lock != "" {
		q = q.Clauses(clause.Locking{Strength: lock})
	}
	var rows []projectRow
	if err := q.Limit(1).Find(&rows).Error; err != nil {
		return nil, internal("buscar projeto", err)
	}
	if len(rows) == 0 || !scope.InStores(rows[0].StoreIDs.V...) {
		return nil, nil
	}
	return &rows[0], nil
}

func (a *API) listProjects(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	q := a.db.WithContext(ctx).Model(&projectRow{}).Where("projects.company_id = ?", scope.CompanyID)
	if len(scope.StoreIDs) > 0 {
		q = q.Where("EXISTS (SELECT 1 FROM jsonb_array_elements_text(projects.store_ids) AS s(id) WHERE s.id IN ?)", scope.StoreIDs)
	}
	// statusMatches() compara o parâmetro como veio, sem aparar.
	if status := r.URL.Query().Get("status"); status != "" {
		q = q.Where("projects.status = ?", status)
	}
	q = whereSearch(q, query(r, "search"), "projects.name", "projects.category",
		"(SELECT string_agg(t.owner, ' ') FROM jsonb_array_elements_text(projects.owners) AS t(owner))")
	page, err := listPage[projectRow](q, "projects.seq DESC", pageParams(r))
	if err != nil {
		return err
	}
	items := make([]Project, len(page.Items))
	for i, row := range page.Items {
		items[i] = row.project()
	}
	return writeJSON(w, r, http.StatusOK, Page[Project]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

func (a *API) getProject(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	row, err := a.findProject(a.db.WithContext(ctx), scopeFrom(ctx), chi.URLParam(r, "id"), "")
	if err != nil {
		return err
	}
	if row == nil {
		return errProjectUnavailable()
	}
	return writeJSON(w, r, http.StatusOK, row.project())
}

func (a *API) createProject(w http.ResponseWriter, r *http.Request) error {
	return a.saveProject(w, r, "")
}

func (a *API) updateProject(w http.ResponseWriter, r *http.Request) error {
	return a.saveProject(w, r, chi.URLParam(r, "id"))
}

// saveProject segue a ordem de checagens do mock: projeto no escopo (404),
// corpo (422), revisão (409), vínculo de clusters (403), referências, datas,
// lojas em uso (422) e nome duplicado (409).
func (a *API) saveProject(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	const invalidMessage = "Revise os dados, os responsáveis e as lojas do projeto."
	var body projectBody
	bodyErr := decode(r, &body)

	var saved Project
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serializa as gravações de projetos da empresa: a unicidade do nome usa a
		// forma normalizada do mock, que não tem coluna própria no esquema.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "projects:"+scope.CompanyID).Error; err != nil {
			return internal("travar projetos da empresa", err)
		}
		var current *projectRow
		if id != "" {
			found, err := a.findProject(tx, scope, id, "UPDATE")
			if err != nil {
				return err
			}
			if found == nil {
				return errProjectUnavailable()
			}
			current = found
		}
		if bodyErr != nil {
			return invalidBody(bodyErr, "INVALID_PROJECT", invalidMessage)
		}
		fields, ok := body.parse(current != nil)
		if !ok {
			return errInvalid("INVALID_PROJECT", invalidMessage)
		}
		if current != nil && fields.Revision != current.Revision {
			return errConflict("STALE_PROJECT", "O projeto foi alterado. Reabra o cadastro para obter a versão atual.")
		}

		storeIDs, clusterIDs, owners := planningUnique(fields.StoreIDs), planningUnique(fields.ClusterIDs), planningUnique(fields.Owners)
		var currentStores, currentClusters []string
		currentCategory := ""
		if current != nil {
			currentStores, currentClusters, currentCategory = current.StoreIDs.V, current.ClusterIDs.V, current.Category
		}
		clustersChanged := len(clusterIDs) != len(currentClusters)
		for _, clusterID := range clusterIDs {
			if !slices.Contains(currentClusters, clusterID) {
				clustersChanged = true
			}
		}
		if clustersChanged && !scope.Can(PermClusterView) {
			return Fail(http.StatusForbidden, "FORBIDDEN", "Você não tem permissão para vincular clusters.")
		}

		valid, err := a.projectReferencesValid(tx, scope.CompanyID, storeIDs, currentStores, clusterIDs, owners, fields.Category, currentCategory)
		if err != nil {
			return err
		}
		if !valid {
			return errInvalid("INVALID_PROJECT_REFERENCES", "Selecione lojas, responsáveis, categoria e clusters disponíveis na empresa.")
		}
		if fields.StartDate != "" && fields.DueDate != "" && fields.DueDate < fields.StartDate {
			return errInvalid("INVALID_PROJECT_DATES", "O prazo deve ser igual ou posterior à data de início.")
		}
		if current != nil {
			var inUse bool
			if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM planograms p JOIN planogram_stores ps ON ps.planogram_id = p.id
				WHERE p.company_id = ? AND p.project_id = ? AND ps.store_id NOT IN ?)`,
				scope.CompanyID, id, storeIDs).Scan(&inUse).Error; err != nil {
				return internal("conferir lojas do projeto", err)
			}
			if inUse {
				return errInvalid("PROJECT_STORE_IN_USE", "Mantenha as lojas com planogramas vinculados a este projeto.")
			}
		}
		var names []string
		if err := tx.Model(&projectRow{}).Where("company_id = ? AND id <> ?", scope.CompanyID, id).Pluck("name", &names).Error; err != nil {
			return internal("conferir nome do projeto", err)
		}
		for _, name := range names {
			if normalize(name) == normalize(fields.Name) {
				return errConflict("DUPLICATE_PROJECT", "Já existe um projeto com esse nome.")
			}
		}

		row := projectRow{
			ID: id, CompanyID: scope.CompanyID, Name: fields.Name, Description: fields.Description,
			Objective: fields.Objective, Category: fields.Category, StoreIDs: NewJSON(storeIDs),
			ClusterIDs: NewJSON(clusterIDs), Owners: NewJSON(owners), Priority: fields.Priority,
			Status: fields.Status, StartDate: fields.StartDate, DueDate: fields.DueDate,
			Revision: 1, UpdatedAt: a.now(),
		}
		if current == nil {
			row.ID = newID()
			if err := tx.Create(&row).Error; err != nil {
				return internal("criar projeto", err)
			}
		} else if err := tx.Exec(`UPDATE projects SET name = ?, description = ?, objective = ?, category = ?,
			store_ids = ?, cluster_ids = ?, owners = ?, priority = ?, status = ?, start_date = ?, due_date = ?,
			revision = ?, updated_at = ? WHERE id = ?`,
			row.Name, row.Description, row.Objective, row.Category, row.StoreIDs, row.ClusterIDs, row.Owners,
			row.Priority, row.Status, row.StartDate, row.DueDate, current.Revision+1, row.UpdatedAt, id,
		).Error; err != nil {
			return internal("atualizar projeto", err)
		}
		// Relê a linha: a resposta sai igual à leitura seguinte (data com a
		// precisão e o fuso do banco).
		var stored projectRow
		if err := tx.Where("id = ?", row.ID).Take(&stored).Error; err != nil {
			return internal("reler projeto", err)
		}
		saved = stored.project()
		return nil
	})
	if err != nil {
		return err
	}
	status := http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	return writeJSON(w, r, status, saved)
}

// projectReferencesValid confere lojas (ativas, ou já vinculadas ao projeto),
// clusters, responsáveis e categoria (ativa, ou a que o projeto já usa).
func (a *API) projectReferencesValid(
	tx *gorm.DB, companyID string, storeIDs, currentStores, clusterIDs, owners []string, category, currentCategory string,
) (bool, error) {
	var stores []struct {
		ID     string
		Active bool
	}
	if err := tx.Raw("SELECT id, active FROM stores WHERE company_id = ? AND id IN ?", companyID, storeIDs).Scan(&stores).Error; err != nil {
		return false, internal("conferir lojas do projeto", err)
	}
	usable := make(map[string]bool, len(stores))
	for _, store := range stores {
		usable[store.ID] = store.Active || slices.Contains(currentStores, store.ID)
	}
	for _, storeID := range storeIDs {
		if !usable[storeID] {
			return false, nil
		}
	}

	if len(clusterIDs) > 0 {
		var found []string
		if err := tx.Raw("SELECT id FROM clusters WHERE company_id = ? AND id IN ?", companyID, clusterIDs).Scan(&found).Error; err != nil {
			return false, internal("conferir clusters do projeto", err)
		}
		for _, clusterID := range clusterIDs {
			if !slices.Contains(found, clusterID) {
				return false, nil
			}
		}
	}

	var company struct{ Owners JSON[[]string] }
	if err := tx.Raw("SELECT owners FROM companies WHERE id = ?", companyID).Scan(&company).Error; err != nil {
		return false, internal("conferir responsáveis do projeto", err)
	}
	for _, owner := range owners {
		if !slices.Contains(company.Owners.V, owner) {
			return false, nil
		}
	}

	// O mock procura a categoria pelo nome exato (sem normalizar).
	var categories []categoryRow
	if err := tx.Where("company_id = ? AND name = ?", companyID, category).Limit(1).Find(&categories).Error; err != nil {
		return false, internal("conferir categoria do projeto", err)
	}
	var found *categoryRow
	if len(categories) > 0 {
		found = &categories[0]
	}
	return allowsCategory(found, currentCategory), nil
}
