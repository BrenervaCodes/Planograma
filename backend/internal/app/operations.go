package app

import (
	"errors"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Operações: clusters, produtos, modelos de equipamento, geometria e recursos da
// loja (alocações, sortimento, execuções e indicadores). Referência:
// src/mocks/operations-handlers.ts, fixture-handlers.ts e operations-data.ts.
//
// Este arquivo tem as rotas, a validação no formato dos schemas zod e os
// cadastros da empresa. A geometria está em operations_geometry.go e os recursos
// da loja em operations_stores.go.

func (a *API) operationsRoutes() []Route {
	return []Route{
		get("/clusters", perms(PermClusterView), a.listClusters),
		get("/clusters/{id}", perms(PermClusterView), a.getCluster),
		post("/clusters", perms(PermClusterManage, PermStoreView), a.createCluster),
		patch("/clusters/{id}", perms(PermClusterManage, PermStoreView), a.updateCluster),

		get("/products", perms(PermProductView), a.listProducts),
		get("/products/{id}", perms(PermProductView), a.getProduct),
		post("/products", perms(PermProductEdit), a.createProduct),
		patch("/products/{id}", perms(PermProductEdit), a.updateProduct),

		get("/fixtures", perms(PermFixtureView), a.listFixtures),
		get("/fixtures/{id}", perms(PermFixtureView), a.getFixture),
		post("/fixtures", perms(PermFixtureManage), a.createFixture),
		patch("/fixtures/{id}", perms(PermFixtureManage), a.updateFixture),
		get("/fixtures/{id}/geometry", perms(PermFixtureView), a.getFixtureGeometry),
		patch("/fixtures/{id}/geometry", perms(PermFixtureView, PermFixtureManage), a.saveFixtureGeometry),

		get("/stores/{id}/fixtures", perms(PermStoreView, PermFixtureView), a.listStoreFixtures),
		post("/stores/{id}/fixtures", perms(PermStoreView, PermStoreManage, PermFixtureView), a.createStoreFixture),
		patch("/stores/{id}/fixtures/{assignmentId}", perms(PermStoreView, PermStoreManage, PermFixtureView), a.updateStoreFixture),
		get("/stores/{id}/assortment", perms(PermStoreView, PermProductView), a.listStoreAssortment),
		get("/stores/{id}/executions", perms(PermStoreView, PermExecutionView), a.listStoreExecutions),
		get("/stores/{id}/indicators", perms(PermStoreView, PermDashboardView), a.getStoreIndicators),
	}
}

// ---------------------------------------------------------------- validação (zod)

// Os corpos são validados como os schemas zod dos mocks (src/contracts/*.ts):
// campos obrigatórios chegam como ponteiro (nil = ausente ou null), textos são
// aparados como String.prototype.trim() e os limites contam unidades UTF-16,
// como String.length.

// opsJSSpace diz se o caractere é removido por String.prototype.trim().
func opsJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00A0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

func opsTrim(value string) string { return strings.TrimFunc(value, opsJSSpace) }

// opsLength é String.length: caracteres fora do plano básico contam dois.
func opsLength(value string) int {
	n := 0
	for _, r := range value {
		if utf16.RuneLen(r) == 2 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// opsText reproduz z.string().trim().min(min).max(max): apara o campo no lugar
// e confere o tamanho.
func opsText(value *string, minLen, maxLen int) bool {
	if value == nil {
		return false
	}
	*value = opsTrim(*value)
	n := opsLength(*value)
	return n >= minLen && n <= maxLen
}

// opsID reproduz z.string().min(1), sem aparar.
func opsID(value *string) bool { return value != nil && *value != "" }

// opsSafeInt reproduz z.number().int() do zod 4, que aceita só inteiros seguros.
func opsSafeInt(value float64) bool {
	return value == math.Trunc(value) && math.Abs(value) <= 1<<53-1
}

// opsRevision reproduz z.number().int().positive().
func opsRevision(value *float64) bool { return value != nil && opsSafeInt(*value) && *value > 0 }

// dimensionFields é o objeto de dimensões do corpo.
type dimensionFields struct {
	Width  *float64 `json:"width"`
	Height *float64 `json:"height"`
	Depth  *float64 `json:"depth"`
}

// valid reproduz o schema dimensions de catalog-validation.ts: medidas
// positivas de até 30000 mm.
func (d *dimensionFields) valid() bool {
	millimeters := func(v *float64) bool { return v != nil && *v > 0 && *v <= 30000 }
	return d != nil && millimeters(d.Width) && millimeters(d.Height) && millimeters(d.Depth)
}

func (d *dimensionFields) dimensions() Dimensions {
	return Dimensions{Width: *d.Width, Height: *d.Height, Depth: *d.Depth}
}

var opsGTINPattern = regexp.MustCompile(`^\d{8}$|^\d{12,14}$`)

// opsValidGTIN é o validGtin() de catalog-validation.ts: 8, 12, 13 ou 14 dígitos
// e o dígito verificador do GS1.
func opsValidGTIN(code string) bool {
	if !opsGTINPattern.MatchString(code) {
		return false
	}
	check := int(code[len(code)-1] - '0')
	total := 0
	for i, position := len(code)-2, 0; i >= 0; i, position = i-1, position+1 {
		weight := 1
		if position%2 == 0 {
			weight = 3
		}
		total += int(code[i]-'0') * weight
	}
	return (10-total%10)%10 == check
}

// ---------------------------------------------------------------- apoio ao banco

// opsLockByID carrega o registro da empresa com FOR UPDATE: revisão e regras de
// unicidade são conferidas e gravadas sem corrida. found é false quando o
// registro não existe na empresa.
func opsLockByID[T any](tx *gorm.DB, dest *T, companyID, id string) (found bool, err error) {
	var rows []T
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("company_id = ? AND id = ?", companyID, id).Limit(1).Find(&rows).Error; err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, nil
	}
	*dest = rows[0]
	return true, nil
}

// opsUniqueViolation diz se err é a violação da restrição única indicada. As
// conferências de duplicidade rodam antes da gravação; a restrição cobre a
// corrida entre duas gravações simultâneas.
func opsUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

// opsWhereActive reproduz statusMatches(activeStatus(item)): `active`, `inactive`
// ou nenhum registro para qualquer outro valor.
func opsWhereActive(q *gorm.DB, status, activeExpr string) *gorm.DB {
	switch status {
	case "":
		return q
	case "active":
		return q.Where(activeExpr)
	case "inactive":
		return q.Where("NOT (" + activeExpr + ")")
	default:
		return q.Where("FALSE")
	}
}

// opsCategoryNamed busca a categoria pelo nome exato, como
// `tenant.categories.find((item) => item.name === name)` nos mocks.
//
// Chamada dentro da transação da gravação, com FOR SHARE: uma renomeação ou
// inativação simultânea espera a gravação terminar (e então atualiza o nome
// gravado nela), ou a gravação espera a renomeação e não acha mais o nome antigo.
// Sem a trava, o registro poderia ficar com um nome que não existe mais.
func opsCategoryNamed(db *gorm.DB, companyID, name string) (*categoryRow, error) {
	var rows []categoryRow
	if err := db.Clauses(clause.Locking{Strength: "SHARE"}).
		Where("company_id = ? AND name = ?", companyID, name).Limit(1).Find(&rows).Error; err != nil {
		return nil, internal("buscar categoria", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// ---------------------------------------------------------------- clusters

var clusterBases = []string{"size", "region", "banner", "sales", "format", "assortment", "profile", "fixtures", "custom"}

type clusterRow struct {
	ID          string
	CompanyID   string
	Name        string
	NameKey     string
	Description string
	Basis       string
	Revision    int
	Seq         int64 `gorm:"->"`
	UpdatedAt   time.Time
}

func (clusterRow) TableName() string { return "clusters" }

// Cluster é o tipo Cluster do contrato. storeIds segue a ordem da lista de
// lojas, como materializeCluster() do mock.
type Cluster struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Basis       string    `json:"basis"`
	StoreIDs    []string  `json:"storeIds"`
	Revision    int       `json:"revision"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// materializeClusters preenche storeIds a partir de store_clusters.
func materializeClusters(db *gorm.DB, companyID string, rows []clusterRow) ([]Cluster, error) {
	out := make([]Cluster, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	var links []struct{ ClusterID, StoreID string }
	if err := db.Raw(`SELECT sc.cluster_id, sc.store_id FROM store_clusters sc JOIN stores s ON s.id = sc.store_id
		WHERE s.company_id = ? AND sc.cluster_id IN ? ORDER BY s.seq DESC`, companyID, ids).Scan(&links).Error; err != nil {
		return nil, internal("buscar lojas dos clusters", err)
	}
	members := make(map[string][]string, len(rows))
	for _, link := range links {
		members[link.ClusterID] = append(members[link.ClusterID], link.StoreID)
	}
	for i, row := range rows {
		out[i] = Cluster{
			ID: row.ID, Name: row.Name, Description: row.Description, Basis: row.Basis,
			StoreIDs: nonNil(members[row.ID]), Revision: row.Revision, UpdatedAt: row.UpdatedAt,
		}
	}
	return out, nil
}

func (a *API) listClusters(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	q := a.db.WithContext(ctx).Model(&clusterRow{}).Where("company_id = ?", scope.CompanyID)
	q = whereSearch(q, query(r, "search"), "name", "description")
	if basis := query(r, "basis"); basis != "" {
		q = q.Where("basis = ?", basis)
	}
	page, err := listPage[clusterRow](q, "seq DESC", pageParams(r))
	if err != nil {
		return err
	}
	items, err := materializeClusters(a.db.WithContext(ctx), scope.CompanyID, page.Items)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, Page[Cluster]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

func (a *API) getCluster(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	db := a.db.WithContext(ctx)
	var rows []clusterRow
	if err := db.Where("company_id = ? AND id = ?", scope.CompanyID, chi.URLParam(r, "id")).Limit(1).Find(&rows).Error; err != nil {
		return internal("buscar cluster", err)
	}
	if len(rows) == 0 {
		return errNotFound("CLUSTER_NOT_FOUND", "Cluster não encontrado.")
	}
	items, err := materializeClusters(db, scope.CompanyID, rows)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, items[0])
}

// clusterFields reproduz clusterSchema (e updateSchema, com revision).
type clusterFields struct {
	Name        *string  `json:"name"`
	Description *string  `json:"description"`
	Basis       *string  `json:"basis"`
	StoreIDs    []string `json:"storeIds"`
	Revision    *float64 `json:"revision"`
}

func (f *clusterFields) valid(update bool) bool {
	if !opsText(f.Name, 2, 100) || !opsText(f.Description, 0, 500) {
		return false
	}
	if f.Basis == nil || !slices.Contains(clusterBases, *f.Basis) || f.StoreIDs == nil {
		return false
	}
	for _, id := range f.StoreIDs {
		if id == "" {
			return false
		}
	}
	return !update || opsRevision(f.Revision)
}

func (a *API) createCluster(w http.ResponseWriter, r *http.Request) error {
	return a.saveCluster(w, r, "")
}

func (a *API) updateCluster(w http.ResponseWriter, r *http.Request) error {
	return a.saveCluster(w, r, chi.URLParam(r, "id"))
}

// saveCluster é o saveCluster() do mock: valida o corpo, a revisão, o nome
// único e as lojas, grava o cluster e ajusta os vínculos. Vínculos mantidos
// conservam a posição em clusterIds da loja; os novos entram no fim.
func (a *API) saveCluster(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	const invalidCode, invalidMessage = "INVALID_CLUSTER", "Revise o nome, o critério e as lojas do cluster."
	duplicate := errConflict("DUPLICATE_CLUSTER_NAME", "Já existe um cluster com esse nome na empresa.")
	var body clusterFields
	if err := decode(r, &body); err != nil {
		return invalidBody(err, invalidCode, invalidMessage)
	}
	if !body.valid(id != "") {
		return errInvalid(invalidCode, invalidMessage)
	}
	members := make([]string, 0, len(body.StoreIDs))
	selected := make(map[string]bool, len(body.StoreIDs))
	for _, storeID := range body.StoreIDs {
		if !selected[storeID] {
			selected[storeID] = true
			members = append(members, storeID)
		}
	}

	var saved Cluster
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current clusterRow
		if id != "" {
			found, err := opsLockByID(tx, &current, scope.CompanyID, id)
			if err != nil {
				return internal("buscar cluster", err)
			}
			if !found {
				return errNotFound("CLUSTER_NOT_FOUND", "Cluster não encontrado.")
			}
			if float64(current.Revision) != *body.Revision {
				return errConflict("STALE_CLUSTER", "O cluster foi alterado. Abra a versão mais recente antes de salvar novamente.")
			}
		}
		nameKey := normalize(*body.Name)
		var duplicates int64
		if err := tx.Model(&clusterRow{}).Where("company_id = ? AND name_key = ? AND id <> ?", scope.CompanyID, nameKey, id).
			Count(&duplicates).Error; err != nil {
			return internal("conferir nome do cluster", err)
		}
		if duplicates > 0 {
			return duplicate
		}
		// As lojas são conferidas contra todas as da empresa (não contra a seleção
		// do workspace), como knownIds no mock.
		var companyStores []string
		if err := tx.Model(&storeRow{}).Where("company_id = ?", scope.CompanyID).Pluck("id", &companyStores).Error; err != nil {
			return internal("conferir lojas do cluster", err)
		}
		known := make(map[string]bool, len(companyStores))
		for _, storeID := range companyStores {
			known[storeID] = true
		}
		for _, storeID := range members {
			if !known[storeID] {
				return errInvalid("INVALID_CLUSTER_STORES", "Uma ou mais lojas estão indisponíveis na empresa ativa.")
			}
		}

		row := clusterRow{
			ID: id, CompanyID: scope.CompanyID, Name: *body.Name, NameKey: nameKey, Description: *body.Description,
			Basis: *body.Basis, Revision: current.Revision + 1, UpdatedAt: a.now(),
		}
		var err error
		if id == "" {
			row.ID = newID()
			err = tx.Create(&row).Error
		} else {
			err = tx.Model(&clusterRow{}).Where("id = ?", id).Updates(map[string]any{
				"name": row.Name, "name_key": row.NameKey, "description": row.Description, "basis": row.Basis,
				"revision": row.Revision, "updated_at": row.UpdatedAt,
			}).Error
		}
		if err != nil {
			if opsUniqueViolation(err, "clusters_company_id_name_key_key") {
				return duplicate
			}
			return internal("gravar cluster", err)
		}

		if len(members) == 0 {
			err = tx.Exec("DELETE FROM store_clusters WHERE cluster_id = ?", row.ID).Error
		} else {
			err = tx.Exec("DELETE FROM store_clusters WHERE cluster_id = ? AND store_id NOT IN ?", row.ID, members).Error
			if err == nil {
				err = tx.Exec(`INSERT INTO store_clusters (store_id, cluster_id)
					SELECT id, ? FROM stores WHERE company_id = ? AND id IN ?
					ON CONFLICT (store_id, cluster_id) DO NOTHING`, row.ID, scope.CompanyID, members).Error
			}
		}
		if err != nil {
			return internal("gravar lojas do cluster", err)
		}

		if err := tx.Where("id = ?", row.ID).Take(&row).Error; err != nil {
			return internal("reler cluster", err)
		}
		items, err := materializeClusters(tx, scope.CompanyID, []clusterRow{row})
		if err != nil {
			return err
		}
		saved = items[0]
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

// ---------------------------------------------------------------- produtos

func (a *API) listProducts(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	q := a.db.WithContext(ctx).Model(&productRow{}).Where("company_id = ?", scope.CompanyID)
	q = whereSearch(q, query(r, "search"), "sku", "coalesce(ean, '')", "name", "category", "brand", "supplier")
	if identifier := normalize(query(r, "identifier")); identifier != "" {
		q = q.Where("(sku_key = ? OR ean = ?)", identifier, identifier)
	}
	switch query(r, "image") {
	case "":
	case "linked":
		q = q.Where("image_id IS NOT NULL")
	case "missing":
		q = q.Where("image_id IS NULL")
	default:
		q = q.Where("FALSE")
	}
	q = opsWhereActive(q, query(r, "status"), "active")
	if category := query(r, "category"); category != "" {
		q = q.Where("category = ?", category)
	}
	page, err := listPage[productRow](q, "seq DESC", pageParams(r))
	if err != nil {
		return err
	}
	items := make([]Product, len(page.Items))
	for i, row := range page.Items {
		items[i] = row.product()
	}
	return writeJSON(w, r, http.StatusOK, Page[Product]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

func (a *API) getProduct(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	var rows []productRow
	if err := a.db.WithContext(ctx).Where("company_id = ? AND id = ?", scope.CompanyID, chi.URLParam(r, "id")).
		Limit(1).Find(&rows).Error; err != nil {
		return internal("buscar produto", err)
	}
	if len(rows) == 0 {
		return errNotFound("PRODUCT_NOT_FOUND", "Produto não encontrado.")
	}
	return writeJSON(w, r, http.StatusOK, rows[0].product())
}

// productFields reproduz productFieldsSchema.partial({ imageId: true }):
// ean e dimensions são obrigatórios e aceitam null; imageId omitido preserva a
// imagem atual.
type productFields struct {
	SKU        *string                    `json:"sku"`
	EAN        Optional[*string]          `json:"ean"`
	Name       *string                    `json:"name"`
	Category   *string                    `json:"category"`
	Brand      *string                    `json:"brand"`
	Supplier   *string                    `json:"supplier"`
	Unit       *string                    `json:"unit"`
	Dimensions Optional[*dimensionFields] `json:"dimensions"`
	ImageID    Optional[*string]          `json:"imageId"`
	Active     *bool                      `json:"active"`
}

func (f *productFields) valid() bool {
	if !opsText(f.SKU, 1, 40) || !opsText(f.Name, 1, 120) || !opsText(f.Category, 1, 120) ||
		!opsText(f.Brand, 1, 120) || !opsText(f.Supplier, 1, 120) {
		return false
	}
	if !f.EAN.Set {
		return false
	}
	if ean := f.EAN.Value; ean != nil {
		*ean = opsTrim(*ean)
		if !opsValidGTIN(*ean) {
			return false
		}
	}
	if f.Unit == nil || (*f.Unit != "un" && *f.Unit != "kg" && *f.Unit != "l") {
		return false
	}
	if !f.Dimensions.Set || (f.Dimensions.Value != nil && !f.Dimensions.Value.valid()) {
		return false
	}
	if f.ImageID.Set && f.ImageID.Value != nil && *f.ImageID.Value == "" {
		return false
	}
	return f.Active != nil
}

func opsSameID(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func (a *API) createProduct(w http.ResponseWriter, r *http.Request) error {
	return a.saveProduct(w, r, "")
}

func (a *API) updateProduct(w http.ResponseWriter, r *http.Request) error {
	return a.saveProduct(w, r, chi.URLParam(r, "id"))
}

// saveProduct é o saveProduct() do mock. Ordem das conferências: corpo,
// existência, categoria, imagem (IMAGE_VIEW só quando a imagem muda), SKU e GTIN.
func (a *API) saveProduct(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	duplicateSKU := errConflict("DUPLICATE_SKU", "Já existe um produto com esse SKU na empresa.")
	duplicateGTIN := errConflict("DUPLICATE_GTIN", "Já existe um produto com esse código de barras na empresa.")
	var body productFields
	if err := decode(r, &body); err != nil {
		return invalidBody(err, "INVALID_PRODUCT", "Revise os dados do produto.")
	}
	if !body.valid() {
		return errInvalid("INVALID_PRODUCT", "Revise os dados do produto.")
	}

	var saved productRow
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current productRow
		if id != "" {
			found, err := opsLockByID(tx, &current, scope.CompanyID, id)
			if err != nil {
				return internal("buscar produto", err)
			}
			if !found {
				return errNotFound("PRODUCT_NOT_FOUND", "Produto não encontrado.")
			}
		}
		category, err := opsCategoryNamed(tx, scope.CompanyID, *body.Category)
		if err != nil {
			return err
		}
		if !allowsCategory(category, current.Category) {
			return errInvalid("INVALID_PRODUCT_CATEGORY", "Selecione uma categoria disponível na empresa.")
		}

		imageID := current.ImageID
		if body.ImageID.Set {
			imageID = body.ImageID.Value
		}
		if !opsSameID(imageID, current.ImageID) {
			if err := scope.Require(PermImageView); err != nil {
				return err
			}
			if imageID != nil {
				// FOR SHARE: a imagem não pode ser arquivada antes do vínculo gravar.
				var available []string
				if err := tx.Raw("SELECT id FROM images WHERE company_id = ? AND id = ? AND active FOR SHARE",
					scope.CompanyID, *imageID).Scan(&available).Error; err != nil {
					return internal("conferir imagem", err)
				}
				if len(available) == 0 {
					return errInvalid("IMAGE_UNAVAILABLE", "Selecione uma imagem ativa da empresa atual.")
				}
			}
		}

		skuKey := normalize(*body.SKU)
		var duplicates int64
		if err := tx.Model(&productRow{}).Where("company_id = ? AND sku_key = ? AND id <> ?", scope.CompanyID, skuKey, id).
			Count(&duplicates).Error; err != nil {
			return internal("conferir SKU", err)
		}
		if duplicates > 0 {
			return duplicateSKU
		}
		if ean := body.EAN.Value; ean != nil {
			if err := tx.Model(&productRow{}).Where("company_id = ? AND ean = ? AND id <> ?", scope.CompanyID, *ean, id).
				Count(&duplicates).Error; err != nil {
				return internal("conferir GTIN", err)
			}
			if duplicates > 0 {
				return duplicateGTIN
			}
		}

		row := productRow{
			ID: id, CompanyID: scope.CompanyID, SKU: *body.SKU, SKUKey: skuKey, EAN: body.EAN.Value,
			Name: *body.Name, Category: *body.Category, Brand: *body.Brand, Supplier: *body.Supplier,
			Unit: *body.Unit, ImageID: imageID, Active: *body.Active, UpdatedAt: a.now(),
		}
		if d := body.Dimensions.Value; d != nil {
			row.Width, row.Height, row.Depth = d.Width, d.Height, d.Depth
		}
		if id == "" {
			row.ID = newID()
			err = tx.Create(&row).Error
		} else {
			err = tx.Model(&productRow{}).Where("id = ?", id).Updates(map[string]any{
				"sku": row.SKU, "sku_key": row.SKUKey, "ean": row.EAN, "name": row.Name, "category": row.Category,
				"brand": row.Brand, "supplier": row.Supplier, "unit": row.Unit, "width": row.Width,
				"height": row.Height, "depth": row.Depth, "image_id": row.ImageID, "active": row.Active,
				"updated_at": row.UpdatedAt,
			}).Error
		}
		switch {
		case err == nil:
		case opsUniqueViolation(err, "products_company_id_sku_key_key"):
			return duplicateSKU
		case opsUniqueViolation(err, "uq_products_ean"):
			return duplicateGTIN
		default:
			return internal("gravar produto", err)
		}
		// Relê para devolver o que foi gravado (medidas em NUMERIC(12,2)).
		if err := tx.Where("id = ?", row.ID).Take(&saved).Error; err != nil {
			return internal("reler produto", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	status := http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	return writeJSON(w, r, status, saved.product())
}

// ---------------------------------------------------------------- modelos de equipamento

var fixtureTypes = []string{"gondola", "endcap", "cooler", "freezer", "display"}

func (a *API) listFixtures(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	q := a.db.WithContext(ctx).Model(&fixtureRow{}).Where("company_id = ?", scope.CompanyID)
	q = whereSearch(q, query(r, "search"), "code", "name")
	q = opsWhereActive(q, query(r, "status"), "active")
	if kind := query(r, "type"); kind != "" {
		q = q.Where("type = ?", kind)
	}
	page, err := listPage[fixtureRow](q, "seq DESC", pageParams(r))
	if err != nil {
		return err
	}
	items := make([]Fixture, len(page.Items))
	for i, row := range page.Items {
		items[i] = row.fixture()
	}
	return writeJSON(w, r, http.StatusOK, Page[Fixture]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

// findFixture busca o modelo da empresa ou responde FIXTURE_NOT_FOUND.
func findFixture(db *gorm.DB, companyID, id string) (fixtureRow, error) {
	var rows []fixtureRow
	if err := db.Where("company_id = ? AND id = ?", companyID, id).Limit(1).Find(&rows).Error; err != nil {
		return fixtureRow{}, internal("buscar equipamento", err)
	}
	if len(rows) == 0 {
		return fixtureRow{}, errFixtureNotFound()
	}
	return rows[0], nil
}

func errFixtureNotFound() *Error {
	return errNotFound("FIXTURE_NOT_FOUND", "Equipamento não encontrado.")
}

func (a *API) getFixture(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	row, err := findFixture(a.db.WithContext(ctx), scopeFrom(ctx).CompanyID, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, row.fixture())
}

// fixtureFields reproduz fixtureFieldsSchema.
type fixtureFields struct {
	Code       *string          `json:"code"`
	Name       *string          `json:"name"`
	Type       *string          `json:"type"`
	Dimensions *dimensionFields `json:"dimensions"`
	ShelfCount *float64         `json:"shelfCount"`
	Active     *bool            `json:"active"`
}

func (f *fixtureFields) valid() bool {
	if !opsText(f.Code, 1, 30) || !opsText(f.Name, 1, 120) {
		return false
	}
	if f.Type == nil || !slices.Contains(fixtureTypes, *f.Type) || !f.Dimensions.valid() {
		return false
	}
	if f.ShelfCount == nil || !opsSafeInt(*f.ShelfCount) || *f.ShelfCount < 0 || *f.ShelfCount > 200 {
		return false
	}
	return f.Active != nil
}

func (a *API) createFixture(w http.ResponseWriter, r *http.Request) error {
	return a.saveFixture(w, r, "")
}

func (a *API) updateFixture(w http.ResponseWriter, r *http.Request) error {
	return a.saveFixture(w, r, chi.URLParam(r, "id"))
}

// saveFixture é o saveFixture() do mock. Com geometria configurada, as novas
// dimensões precisam conter os módulos (FIXTURE_DIMENSIONS_CONFLICT) e
// shelfCount passa a ser o total de prateleiras. Toda edição troca a revisão da
// geometria, que o cliente precisa reabrir.
func (a *API) saveFixture(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	duplicate := errConflict("DUPLICATE_FIXTURE_CODE", "Já existe um equipamento com esse código na empresa.")
	var body fixtureFields
	if err := decode(r, &body); err != nil {
		return invalidBody(err, "INVALID_FIXTURE", "Revise os dados do equipamento.")
	}
	if !body.valid() {
		return errInvalid("INVALID_FIXTURE", "Revise os dados do equipamento.")
	}

	var saved fixtureRow
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current fixtureRow
		if id != "" {
			found, err := opsLockByID(tx, &current, scope.CompanyID, id)
			if err != nil {
				return internal("buscar equipamento", err)
			}
			if !found {
				return errFixtureNotFound()
			}
		}
		codeKey := normalize(*body.Code)
		var duplicates int64
		if err := tx.Model(&fixtureRow{}).Where("company_id = ? AND code_key = ? AND id <> ?", scope.CompanyID, codeKey, id).
			Count(&duplicates).Error; err != nil {
			return internal("conferir código do equipamento", err)
		}
		if duplicates > 0 {
			return duplicate
		}
		dims := body.Dimensions.dimensions()
		shelves := int(*body.ShelfCount)
		if modules := current.Modules.V; modules != nil {
			if message := geometryError(dims, modules, false); message != "" {
				return errInvalid("FIXTURE_DIMENSIONS_CONFLICT", message)
			}
			shelves = shelfCount(modules)
		}

		row := fixtureRow{
			ID: id, CompanyID: scope.CompanyID, Code: *body.Code, CodeKey: codeKey, Name: *body.Name,
			Type: *body.Type, Width: dims.Width, Height: dims.Height, Depth: dims.Depth, ShelfCount: shelves,
			Active: *body.Active, UpdatedAt: a.now(),
		}
		var err error
		if id == "" {
			row.ID = newID()
			err = tx.Create(&row).Error
		} else {
			err = tx.Model(&fixtureRow{}).Where("id = ?", id).Updates(map[string]any{
				"code": row.Code, "code_key": row.CodeKey, "name": row.Name, "type": row.Type,
				"width": row.Width, "height": row.Height, "depth": row.Depth, "shelf_count": row.ShelfCount,
				"active": row.Active, "geometry_revision": newID(), "updated_at": row.UpdatedAt,
			}).Error
		}
		if err != nil {
			if opsUniqueViolation(err, "fixtures_company_id_code_key_key") {
				return duplicate
			}
			return internal("gravar equipamento", err)
		}
		if err := tx.Where("id = ?", row.ID).Take(&saved).Error; err != nil {
			return internal("reler equipamento", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	status := http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	return writeJSON(w, r, status, saved.fixture())
}
