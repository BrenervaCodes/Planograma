package app

import (
	"database/sql"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Recursos da loja: alocações de equipamento, sortimento, execuções e
// indicadores. Referência: saveAllocation() em src/mocks/fixture-handlers.ts e
// storeFixtures, storeAssortment, storeExecutions e storeIndicators em
// src/mocks/operations-data.ts. As leituras respeitam a seleção de lojas
// (findStore é o scopedStore do mock).

// ---------------------------------------------------------------- alocações

// fixtureAllocationRow é a alocação de um modelo na loja (store_fixtures).
type fixtureAllocationRow struct {
	ID        string
	CompanyID string
	StoreID   string
	FixtureID string
	Aisle     string
	Position  string
	Category  string
	Active    bool
	Revision  int
	Seq       int64 `gorm:"->"`
}

func (fixtureAllocationRow) TableName() string { return "store_fixtures" }

// StoreFixture é o tipo do contrato: os dados atuais do modelo (id é o do
// modelo) e os da alocação. active só é verdadeiro com modelo e alocação ativos.
type StoreFixture struct {
	Fixture
	AssignmentID       string `json:"assignmentId"`
	AssignmentRevision int    `json:"assignmentRevision"`
	AssignmentActive   bool   `json:"assignmentActive"`
	ModelActive        bool   `json:"modelActive"`
	Aisle              string `json:"aisle"`
	Position           string `json:"position"`
	Category           string `json:"category"`
}

// projectStoreFixture é projectStoreFixture() de operations-data.ts.
func projectStoreFixture(model fixtureRow, allocation fixtureAllocationRow) StoreFixture {
	fixture := model.fixture()
	fixture.Active = model.Active && allocation.Active
	return StoreFixture{
		Fixture: fixture, AssignmentID: allocation.ID, AssignmentRevision: allocation.Revision,
		AssignmentActive: allocation.Active, ModelActive: model.Active,
		Aisle: allocation.Aisle, Position: allocation.Position, Category: allocation.Category,
	}
}

// storeFixtureView é a linha da lista: alocação com os dados do modelo, sem
// carregar o documento de geometria.
type storeFixtureView struct {
	ID                 string
	Code               string
	Name               string
	Type               string
	Width              float64
	Height             float64
	Depth              float64
	ShelfCount         int
	Active             bool
	UpdatedAt          time.Time
	GeometryConfigured bool
	AssignmentID       string
	AssignmentRevision int
	AssignmentActive   bool
	Aisle              string
	Position           string
	Category           string
}

const storeFixtureColumns = `f.id, f.code, f.name, f.type, f.width, f.height, f.depth, f.shelf_count, f.active,
	f.updated_at, f.modules IS NOT NULL AS geometry_configured, sf.id AS assignment_id,
	sf.revision AS assignment_revision, sf.active AS assignment_active, sf.aisle, sf.position, sf.category`

func (v storeFixtureView) storeFixture() StoreFixture {
	return StoreFixture{
		Fixture: Fixture{
			ID: v.ID, Code: v.Code, Name: v.Name, Type: v.Type,
			Dimensions: Dimensions{Width: v.Width, Height: v.Height, Depth: v.Depth},
			ShelfCount: v.ShelfCount, Active: v.Active && v.AssignmentActive, UpdatedAt: v.UpdatedAt,
			GeometryConfigured: v.GeometryConfigured,
		},
		AssignmentID: v.AssignmentID, AssignmentRevision: v.AssignmentRevision, AssignmentActive: v.AssignmentActive,
		ModelActive: v.Active, Aisle: v.Aisle, Position: v.Position, Category: v.Category,
	}
}

// listStoreFixtures lista as alocações da loja, as mais recentes primeiro.
// geometry=configured deixa só modelos com geometria gravada e prateleiras.
func (a *API) listStoreFixtures(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	storeID := chi.URLParam(r, "id")
	db := a.db.WithContext(ctx)
	if _, err := a.findStore(db, scope, storeID); err != nil {
		return err
	}
	q := db.Table("store_fixtures AS sf").Joins("JOIN fixtures f ON f.id = sf.fixture_id").Select(storeFixtureColumns).
		Where("sf.company_id = ? AND sf.store_id = ?", scope.CompanyID, storeID)
	q = whereSearch(q, query(r, "search"), "f.code", "f.name", "sf.aisle", "sf.position", "sf.category")
	if query(r, "geometry") == "configured" {
		q = q.Where("f.modules IS NOT NULL AND f.shelf_count > 0")
	}
	q = opsWhereActive(q, query(r, "status"), "f.active AND sf.active")
	page, err := listPage[storeFixtureView](q, "sf.seq DESC", pageParams(r))
	if err != nil {
		return err
	}
	items := make([]StoreFixture, len(page.Items))
	for i, view := range page.Items {
		items[i] = view.storeFixture()
	}
	return writeJSON(w, r, http.StatusOK, Page[StoreFixture]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

// allocationFields reproduz allocationFields (e allocationUpdate, com revision).
type allocationFields struct {
	FixtureID *string  `json:"fixtureId"`
	Aisle     *string  `json:"aisle"`
	Position  *string  `json:"position"`
	Category  *string  `json:"category"`
	Active    *bool    `json:"active"`
	Revision  *float64 `json:"revision"`
}

func (f *allocationFields) valid(update bool) bool {
	if !opsID(f.FixtureID) || !opsText(f.Aisle, 1, 60) || !opsText(f.Position, 1, 40) ||
		!opsText(f.Category, 0, 120) || f.Active == nil {
		return false
	}
	return !update || opsRevision(f.Revision)
}

func (a *API) createStoreFixture(w http.ResponseWriter, r *http.Request) error {
	return a.saveStoreFixture(w, r, "")
}

func (a *API) updateStoreFixture(w http.ResponseWriter, r *http.Request) error {
	return a.saveStoreFixture(w, r, chi.URLParam(r, "assignmentId"))
}

// saveStoreFixture é saveAllocation() de fixture-handlers.ts. Ordem do mock:
// loja (404), alocação (404), corpo (422), revisão (409), modelo (422),
// categoria (422) e posição ativa (409).
func (a *API) saveStoreFixture(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	storeID := chi.URLParam(r, "id")
	const invalidCode, invalidMessage = "INVALID_FIXTURE_ASSIGNMENT", "Revise o equipamento, o corredor e a posição."
	var body allocationFields
	decodeErr := decode(r, &body)

	var saved StoreFixture
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// A posição ativa única não tem restrição no banco (a comparação usa
		// normalize). O bloqueio da loja serializa as gravações de alocação dela
		// sem impedir leituras nem as chaves estrangeiras das outras tabelas.
		var stores []string
		if scope.InStores(storeID) {
			if err := tx.Model(&storeRow{}).Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).
				Where("company_id = ? AND id = ?", scope.CompanyID, storeID).Pluck("id", &stores).Error; err != nil {
				return internal("buscar loja", err)
			}
		}
		if len(stores) == 0 {
			return errNotFound("STORE_NOT_FOUND", "Loja indisponível no contexto selecionado.")
		}

		var current fixtureAllocationRow
		if id != "" {
			var rows []fixtureAllocationRow
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("company_id = ? AND store_id = ? AND id = ?", scope.CompanyID, storeID, id).
				Limit(1).Find(&rows).Error; err != nil {
				return internal("buscar alocação", err)
			}
			if len(rows) == 0 {
				return errNotFound("FIXTURE_ASSIGNMENT_NOT_FOUND", "Alocação não encontrada nesta loja.")
			}
			current = rows[0]
		}
		if decodeErr != nil {
			return invalidBody(decodeErr, invalidCode, invalidMessage)
		}
		if !body.valid(id != "") {
			return errInvalid(invalidCode, invalidMessage)
		}
		if id != "" && float64(current.Revision) != *body.Revision {
			return errConflict("STALE_FIXTURE_ASSIGNMENT", "A alocação foi alterada. Reabra a alocação para obter a versão atual.")
		}

		fixtureID, active := *body.FixtureID, *body.Active
		var models []fixtureRow
		if err := tx.Where("company_id = ? AND id = ?", scope.CompanyID, fixtureID).Limit(1).Find(&models).Error; err != nil {
			return internal("buscar equipamento", err)
		}
		// Modelo inativo só continua em uma alocação que já o usa e que não está
		// sendo reativada.
		if len(models) == 0 || (!models[0].Active && (current.FixtureID != fixtureID || (active && !current.Active))) {
			return errInvalid("FIXTURE_UNAVAILABLE", "Selecione um modelo ativo da empresa atual.")
		}
		if category := *body.Category; category != "" {
			found, err := opsCategoryNamed(tx, scope.CompanyID, category)
			if err != nil {
				return err
			}
			if !allowsCategory(found, current.Category) {
				return errInvalid("INVALID_FIXTURE_CATEGORY", "Selecione uma categoria disponível na empresa.")
			}
		}
		if active {
			var others []fixtureAllocationRow
			if err := tx.Select("aisle", "position").
				Where("company_id = ? AND store_id = ? AND active AND id <> ?", scope.CompanyID, storeID, id).
				Find(&others).Error; err != nil {
				return internal("conferir posição", err)
			}
			aisle, position := normalize(*body.Aisle), normalize(*body.Position)
			for _, other := range others {
				if normalize(other.Aisle) == aisle && normalize(other.Position) == position {
					return errConflict("DUPLICATE_FIXTURE_POSITION", "Já existe uma alocação ativa nesse corredor e posição.")
				}
			}
		}

		row := fixtureAllocationRow{
			ID: id, CompanyID: scope.CompanyID, StoreID: storeID, FixtureID: fixtureID, Aisle: *body.Aisle,
			Position: *body.Position, Category: *body.Category, Active: active, Revision: current.Revision + 1,
		}
		var err error
		if id == "" {
			row.ID = newID()
			err = tx.Create(&row).Error
		} else {
			err = tx.Model(&fixtureAllocationRow{}).Where("id = ?", id).Updates(map[string]any{
				"fixture_id": row.FixtureID, "aisle": row.Aisle, "position": row.Position,
				"category": row.Category, "active": row.Active, "revision": row.Revision,
			}).Error
		}
		if err != nil {
			return internal("gravar alocação", err)
		}
		saved = projectStoreFixture(models[0], row)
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

// ---------------------------------------------------------------- sortimento

// AssortmentItem é o tipo do contrato. active só é verdadeiro com o item do
// sortimento e o produto ativos.
type AssortmentItem struct {
	ProductID string  `json:"productId"`
	SKU       string  `json:"sku" gorm:"column:sku"`
	Name      string  `json:"name"`
	Category  string  `json:"category"`
	Unit      string  `json:"unit"`
	Stock     int     `json:"stock"`
	Price     float64 `json:"price"`
	Active    bool    `json:"active"`
}

// listStoreAssortment segue a ordem de cadastro do sortimento, como o mock.
func (a *API) listStoreAssortment(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	storeID := chi.URLParam(r, "id")
	db := a.db.WithContext(ctx)
	if _, err := a.findStore(db, scope, storeID); err != nil {
		return err
	}
	q := db.Table("assortment AS a").Joins("JOIN products p ON p.id = a.product_id").
		Select("p.id AS product_id, p.sku, p.name, p.category, p.unit, a.stock, a.price, a.active AND p.active AS active").
		Where("a.company_id = ? AND a.store_id = ?", scope.CompanyID, storeID)
	q = whereSearch(q, query(r, "search"), "p.sku", "p.name", "p.category")
	q = opsWhereActive(q, query(r, "status"), "a.active AND p.active")
	if category := query(r, "category"); category != "" {
		q = q.Where("p.category = ?", category)
	}
	page, err := listPage[AssortmentItem](q, "a.seq", pageParams(r))
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, page)
}

// ---------------------------------------------------------------- execuções

// StoreExecution é o tipo do contrato: a execução de uma publicação na loja.
type StoreExecution struct {
	ID            string     `json:"id"`
	PublicationID string     `json:"publicationId"`
	PlanogramID   string     `json:"planogramId"`
	Planogram     string     `json:"planogram"`
	Status        string     `json:"status"`
	DueAt         time.Time  `json:"dueAt"`
	ExecutionRate float64    `json:"executionRate"`
	CompletedAt   *time.Time `json:"completedAt"`
}

// storeExecutions são as execuções da loja em publicações não agendadas, na
// ordem da lista de publicações (as mais recentes primeiro).
func storeExecutions(db *gorm.DB, companyID, storeID string) *gorm.DB {
	return db.Table("executions AS e").Joins("JOIN publications p ON p.id = e.publication_id").
		Where("e.company_id = ? AND e.store_id = ? AND p.status <> 'scheduled'", companyID, storeID)
}

func (a *API) listStoreExecutions(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	storeID := chi.URLParam(r, "id")
	db := a.db.WithContext(ctx)
	if _, err := a.findStore(db, scope, storeID); err != nil {
		return err
	}
	q := storeExecutions(db, scope.CompanyID, storeID).
		Select("e.id, e.publication_id, p.planogram_id, p.planogram, e.status, e.due_at, e.execution_rate, e.completed_at")
	q = whereSearch(q, query(r, "search"), "p.planogram")
	if status := query(r, "status"); status != "" {
		q = q.Where("e.status = ?", status)
	}
	page, err := listPage[StoreExecution](q, "p.seq DESC, e.seq", pageParams(r))
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, page)
}

// ---------------------------------------------------------------- indicadores

// StoreIndicators é o tipo do contrato. executionRate é null quando a loja não
// tem execuções.
type StoreIndicators struct {
	UpdatedAt           time.Time `json:"updatedAt"`
	ActiveSkus          int64     `json:"activeSkus"`
	Fixtures            int64     `json:"fixtures"`
	LinkedPlanograms    int64     `json:"linkedPlanograms"`
	Publications        int64     `json:"publications"`
	PendingExecutions   int64     `json:"pendingExecutions"`
	CompletedExecutions int64     `json:"completedExecutions"`
	ExecutionRate       *float64  `json:"executionRate"`
}

// getStoreIndicators é storeIndicators() de operations-data.ts.
func (a *API) getStoreIndicators(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	storeID := chi.URLParam(r, "id")
	db := a.db.WithContext(ctx)
	if _, err := a.findStore(db, scope, storeID); err != nil {
		return err
	}
	var counts struct {
		ActiveSkus, Fixtures, LinkedPlanograms, Publications, Executions, Completed int64
	}
	if err := db.Raw(`SELECT
		(SELECT count(*) FROM assortment a JOIN products p ON p.id = a.product_id
			WHERE a.company_id = @company AND a.store_id = @store AND a.active AND p.active) AS active_skus,
		(SELECT count(*) FROM store_fixtures sf JOIN fixtures f ON f.id = sf.fixture_id
			WHERE sf.company_id = @company AND sf.store_id = @store AND sf.active AND f.active) AS fixtures,
		(SELECT count(*) FROM planogram_stores ps JOIN planograms pl ON pl.id = ps.planogram_id
			WHERE pl.company_id = @company AND ps.store_id = @store) AS linked_planograms,
		(SELECT count(*) FROM publications
			WHERE company_id = @company AND store_ids @> jsonb_build_array(CAST(@store AS text))) AS publications,
		(SELECT count(*) FROM executions e JOIN publications p ON p.id = e.publication_id
			WHERE e.company_id = @company AND e.store_id = @store AND p.status <> 'scheduled') AS executions,
		(SELECT count(*) FROM executions e JOIN publications p ON p.id = e.publication_id
			WHERE e.company_id = @company AND e.store_id = @store AND p.status <> 'scheduled'
			AND e.status = 'done') AS completed`,
		sql.Named("company", scope.CompanyID), sql.Named("store", storeID)).Scan(&counts).Error; err != nil {
		return internal("calcular indicadores da loja", err)
	}
	indicators := StoreIndicators{
		UpdatedAt: a.now(), ActiveSkus: counts.ActiveSkus, Fixtures: counts.Fixtures,
		LinkedPlanograms: counts.LinkedPlanograms, Publications: counts.Publications,
		PendingExecutions: counts.Executions - counts.Completed, CompletedExecutions: counts.Completed,
	}
	if counts.Executions > 0 {
		rate := float64(counts.Completed) / float64(counts.Executions) * 100
		indicators.ExecutionRate = &rate
	}
	return writeJSON(w, r, http.StatusOK, indicators)
}
