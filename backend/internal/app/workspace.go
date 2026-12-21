package app

import (
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"
)

// Workspace, lojas, planogramas (leitura), publicações e notificações.
// Referência: src/mocks/handlers.ts.

func (a *API) workspaceRoutes() []Route {
	return []Route{
		get("/workspace", nil, a.getWorkspace),
		get("/dashboard", perms(PermDashboardView), a.getDashboard),
		get("/planograms", perms(PermPlanogramView), a.listPlanograms),
		get("/planograms/{id}", perms(PermPlanogramView), a.getPlanogram),
		get("/publications", perms(PermPublicationView), a.listPublications),
		get("/stores", perms(PermStoreView), a.listStores),
		get("/stores/{id}", perms(PermStoreView), a.getStore),
		post("/stores", perms(PermStoreManage), a.createStore),
		patch("/stores/{id}", perms(PermStoreManage), a.updateStore),
		get("/notifications", nil, a.listNotifications),
		patch("/notifications/read-all", nil, a.readAllNotifications),
		patch("/notifications/{id}/read", nil, a.readNotification),
	}
}

func (a *API) getWorkspace(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	stores, err := a.companyStores(ctx, scope.CompanyID)
	if err != nil {
		return err
	}
	var company struct{ Owners JSON[[]string] }
	if err := a.db.WithContext(ctx).Raw("SELECT owners FROM companies WHERE id = ?", scope.CompanyID).Scan(&company).Error; err != nil {
		return internal("buscar empresa", err)
	}
	var clusters []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := a.db.WithContext(ctx).Raw(
		"SELECT id, name FROM clusters WHERE company_id = ? ORDER BY seq DESC", scope.CompanyID,
	).Scan(&clusters).Error; err != nil {
		return internal("listar clusters", err)
	}
	var categories []categoryRow
	if err := a.db.WithContext(ctx).Where("company_id = ?", scope.CompanyID).Order("seq DESC").Find(&categories).Error; err != nil {
		return internal("listar categorias", err)
	}
	names, active := make([]string, 0, len(categories)), make([]string, 0, len(categories))
	for _, c := range categories {
		names = append(names, c.Name)
		if c.Active {
			active = append(active, c.Name)
		}
	}
	owners := company.Owners.V
	if owners == nil {
		owners = []string{}
	}
	if clusters == nil {
		clusters = []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}{}
	}
	return writeJSON(w, r, http.StatusOK, map[string]any{
		"stores":           stores,
		"owners":           owners,
		"clusters":         clusters,
		"categories":       names,
		"activeCategories": active,
	})
}

// ---------------------------------------------------------------- planogramas (leitura)

func (a *API) listPlanograms(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	q := a.db.WithContext(ctx).Model(&planogramRow{}).Where("planograms.company_id = ?", scope.CompanyID)

	if projectID := query(r, "projectId"); projectID != "" {
		if err := scope.Require(PermProjectView); err != nil {
			return err
		}
		q = q.Where("planograms.project_id = ?", projectID)
	}
	if clusterID := query(r, "clusterId"); clusterID != "" {
		if err := scope.Require(PermClusterView); err != nil {
			return err
		}
		q = q.Where(`EXISTS (SELECT 1 FROM planogram_stores ps JOIN store_clusters sc ON sc.store_id = ps.store_id
			WHERE ps.planogram_id = planograms.id AND sc.cluster_id = ?)`, clusterID)
	}
	if len(scope.StoreIDs) > 0 {
		q = q.Where("EXISTS (SELECT 1 FROM planogram_stores ps WHERE ps.planogram_id = planograms.id AND ps.store_id IN ?)", scope.StoreIDs)
	}
	if status := query(r, "status"); status != "" {
		q = q.Where("planograms.status = ?", status)
	}
	q = whereSearch(q, query(r, "search"), "planograms.name", "planograms.code", "planograms.category", "planograms.owner")

	page, err := listPage[planogramRow](q, "planograms.seq DESC", pageParams(r))
	if err != nil {
		return err
	}
	items, err := a.planogramsWithStores(ctx, page.Items)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, Page[Planogram]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

func (a *API) getPlanogram(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	planogram, err := a.findPlanogram(a.db.WithContext(ctx), scope, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, planogram)
}

// findPlanogram busca o resumo respeitando a seleção de lojas.
func (a *API) findPlanogram(db *gorm.DB, scope *Scope, id string) (Planogram, error) {
	var rows []planogramRow
	if err := db.Where("company_id = ? AND id = ?", scope.CompanyID, id).Limit(1).Find(&rows).Error; err != nil {
		return Planogram{}, internal("buscar planograma", err)
	}
	if len(rows) == 0 {
		return Planogram{}, errNotFound("NOT_FOUND", "Planograma indisponível no contexto selecionado.")
	}
	items, err := a.planogramsWithStores(db.Statement.Context, rows)
	if err != nil {
		return Planogram{}, err
	}
	if !scope.InStores(items[0].StoreIDs...) {
		return Planogram{}, errNotFound("NOT_FOUND", "Planograma indisponível no contexto selecionado.")
	}
	return items[0], nil
}

// ---------------------------------------------------------------- publicações

func (a *API) listPublications(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	q := a.db.WithContext(ctx).Model(&publicationRow{}).Where("company_id = ?", scope.CompanyID)
	if len(scope.StoreIDs) > 0 {
		q = q.Where("EXISTS (SELECT 1 FROM jsonb_array_elements_text(store_ids) AS s(id) WHERE s.id IN ?)", scope.StoreIDs)
	}
	if status := query(r, "status"); status != "" {
		q = q.Where("status = ?", status)
	}
	q = whereSearch(q, query(r, "search"), "planogram", "owner")
	page, err := listPage[publicationRow](q, "seq DESC", pageParams(r))
	if err != nil {
		return err
	}
	items := make([]Publication, len(page.Items))
	for i, row := range page.Items {
		items[i] = row.publication()
	}
	return writeJSON(w, r, http.StatusOK, Page[Publication]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

// ---------------------------------------------------------------- lojas

func (a *API) listStores(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	q := a.db.WithContext(ctx).Model(&storeRow{}).Where("stores.company_id = ?", scope.CompanyID)
	if len(scope.StoreIDs) > 0 {
		q = q.Where("stores.id IN ?", scope.StoreIDs)
	}
	if region := query(r, "region"); region != "" {
		q = q.Where("stores.region = ?", region)
	}
	if banner := query(r, "banner"); banner != "" {
		q = q.Where("stores.banner = ?", banner)
	}
	if clusterID := query(r, "clusterId"); clusterID != "" {
		q = q.Where("EXISTS (SELECT 1 FROM store_clusters sc WHERE sc.store_id = stores.id AND sc.cluster_id = ?)", clusterID)
	}
	switch query(r, "status") {
	case "active":
		q = q.Where("stores.active")
	case "inactive":
		q = q.Where("NOT stores.active")
	case "":
	default:
		q = q.Where("FALSE")
	}
	q = whereSearch(q, query(r, "search"), "stores.name", "stores.code", "stores.city", "stores.region", "stores.banner")
	page, err := listPage[storeRow](q, "stores.seq DESC", pageParams(r))
	if err != nil {
		return err
	}
	items, err := a.storesWithClusters(ctx, page.Items)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, Page[Store]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

// findStore busca a loja da empresa respeitando a seleção de lojas. É o
// scopedStore() dos mocks.
func (a *API) findStore(db *gorm.DB, scope *Scope, id string) (Store, error) {
	notFound := errNotFound("STORE_NOT_FOUND", "Loja indisponível no contexto selecionado.")
	if !scope.InStores(id) {
		return Store{}, notFound
	}
	var rows []storeRow
	if err := db.Where("company_id = ? AND id = ?", scope.CompanyID, id).Limit(1).Find(&rows).Error; err != nil {
		return Store{}, internal("buscar loja", err)
	}
	if len(rows) == 0 {
		return Store{}, notFound
	}
	stores, err := a.storesWithClusters(db.Statement.Context, rows)
	if err != nil {
		return Store{}, err
	}
	return stores[0], nil
}

func (a *API) getStore(w http.ResponseWriter, r *http.Request) error {
	store, err := a.findStore(a.db.WithContext(r.Context()), scopeFrom(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, store)
}

type storeFields struct {
	Code      *string  `json:"code"`
	Name      *string  `json:"name"`
	Banner    *string  `json:"banner"`
	Region    *string  `json:"region"`
	City      *string  `json:"city"`
	State     *string  `json:"state"`
	Format    *string  `json:"format"`
	SalesArea *float64 `json:"salesArea"`
	Owner     *string  `json:"owner"`
	Active    *bool    `json:"active"`
	Notes     *string  `json:"notes"`
}

var stateCode = regexp.MustCompile(`^[A-Z]{2}$`)

// valid reproduz o storeSchema do mock (trim nos textos).
func (f *storeFields) valid() bool {
	text := func(p *string, minLen, maxLen int) bool {
		if p == nil {
			return false
		}
		*p = strings.TrimSpace(*p)
		n := utf8.RuneCountInString(*p)
		return n >= minLen && (maxLen == 0 || n <= maxLen)
	}
	if !text(f.Code, 1, 30) || !text(f.Name, 2, 120) || !text(f.Banner, 1, 120) ||
		!text(f.Region, 1, 120) || !text(f.City, 1, 120) || !text(f.Format, 1, 120) || !text(f.Owner, 1, 120) {
		return false
	}
	if f.State == nil || !stateCode.MatchString(*f.State) {
		return false
	}
	if f.SalesArea == nil || *f.SalesArea <= 0 || *f.SalesArea > 1e9 || f.Active == nil {
		return false
	}
	return f.Notes != nil && utf8.RuneCountInString(*f.Notes) <= 500
}

func (a *API) createStore(w http.ResponseWriter, r *http.Request) error {
	return a.saveStore(w, r, "")
}

func (a *API) updateStore(w http.ResponseWriter, r *http.Request) error {
	return a.saveStore(w, r, chi.URLParam(r, "id"))
}

func (a *API) saveStore(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	var body storeFields
	if err := decode(r, &body); err != nil {
		return invalidBody(err, "INVALID_STORE", "Revise os dados da loja.")
	}
	if !body.valid() {
		return errInvalid("INVALID_STORE", "Revise os dados da loja.")
	}

	var saved Store
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if id != "" {
			var count int64
			if err := tx.Model(&storeRow{}).Where("company_id = ? AND id = ?", scope.CompanyID, id).Count(&count).Error; err != nil {
				return internal("buscar loja", err)
			}
			if count == 0 {
				return errNotFound("STORE_NOT_FOUND", "Loja não encontrada.")
			}
		}
		var duplicate int64
		if err := tx.Model(&storeRow{}).Where("company_id = ? AND code_key = ? AND id <> ?", scope.CompanyID, normalize(*body.Code), id).
			Count(&duplicate).Error; err != nil {
			return internal("conferir código da loja", err)
		}
		if duplicate > 0 {
			return errConflict("DUPLICATE_STORE_CODE", "Já existe uma loja com esse código ERP.")
		}
		row := storeRow{
			ID: id, CompanyID: scope.CompanyID, Code: *body.Code, CodeKey: normalize(*body.Code),
			Name: *body.Name, Banner: *body.Banner, Region: *body.Region, City: *body.City,
			State: *body.State, Format: *body.Format, SalesArea: *body.SalesArea, Owner: *body.Owner,
			Active: *body.Active, Notes: *body.Notes, UpdatedAt: a.now(),
		}
		if id == "" {
			row.ID = newID()
			if err := tx.Create(&row).Error; err != nil {
				return internal("criar loja", err)
			}
		} else if err := tx.Model(&storeRow{}).Where("id = ?", id).Select(
			"code", "code_key", "name", "banner", "region", "city", "state", "format", "sales_area",
			"owner", "active", "notes", "updated_at",
		).Updates(&row).Error; err != nil {
			return internal("atualizar loja", err)
		}
		stores, err := a.storesWithClusters(ctx, []storeRow{row})
		if err != nil {
			return err
		}
		saved = stores[0]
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

// ---------------------------------------------------------------- notificações

func (a *API) listNotifications(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	rows := []notificationRow{}
	if err := a.db.WithContext(ctx).Where("company_id = ?", scope.CompanyID).
		Order("created_at DESC, seq DESC").Find(&rows).Error; err != nil {
		return internal("listar notificações", err)
	}
	return writeJSON(w, r, http.StatusOK, rows)
}

func (a *API) readAllNotifications(w http.ResponseWriter, r *http.Request) error {
	scope := scopeFrom(r.Context())
	if err := a.db.WithContext(r.Context()).Model(&notificationRow{}).
		Where("company_id = ?", scope.CompanyID).Update("read", true).Error; err != nil {
		return internal("marcar notificações", err)
	}
	return noContent(w)
}

func (a *API) readNotification(w http.ResponseWriter, r *http.Request) error {
	scope := scopeFrom(r.Context())
	result := a.db.WithContext(r.Context()).Model(&notificationRow{}).
		Where("company_id = ? AND id = ?", scope.CompanyID, chi.URLParam(r, "id")).Update("read", true)
	if result.Error != nil {
		return internal("marcar notificação", result.Error)
	}
	if result.RowsAffected == 0 {
		return errNotFound("NOT_FOUND", "Notificação não encontrada.")
	}
	return noContent(w)
}
