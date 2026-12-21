package app

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// queries: central de consultas. Referência: src/mocks/query-handlers.ts,
// src/contracts/queries.ts e docs/QUERY_FLOW.md.
//
// A consulta é declarativa e só de leitura: fonte, filtros, colunas, ordenação
// e página. O volume de uma empresa é pequeno, então os registros da fonte são
// lidos do banco e filtrados, ordenados e paginados em memória, com a mesma
// semântica do mock (inclusive a comparação de textos do Intl.Collator).

func (a *API) queryRoutes() []Route {
	// As duas fontes exigem QUERY_VIEW e PRODUCT_VIEW; o sortimento confere
	// STORE_VIEW no handler, como o mock.
	return []Route{
		get("/queries/options", perms(PermQueryView, PermProductView), a.queryOptions),
		post("/queries/run", perms(PermQueryView, PermProductView), a.runQuery),
	}
}

// queryColumnNames são as chaves de queryColumnLabels, na ordem do contrato.
var queryColumnNames = []string{
	"sku", "name", "ean", "category", "brand", "supplier", "unit", "active", "width", "height", "depth",
	"updatedAt", "storeName", "storeCode", "price", "stock",
}

// querySourceColumns é o queryColumns do contrato: as colunas de cada fonte.
var querySourceColumns = map[string][]string{
	"products":   {"sku", "name", "ean", "category", "brand", "supplier", "unit", "active", "width", "height", "depth", "updatedAt"},
	"assortment": {"storeName", "storeCode", "sku", "name", "ean", "category", "brand", "unit", "stock", "price", "active"},
}

// queryCollator reproduz `new Intl.Collator('pt-BR', { numeric: true,
// sensitivity: 'base' })`: ignora caixa e acentos e compara números pelo
// valor. Um Collator não pode ser compartilhado entre goroutines.
func queryCollator() *collate.Collator {
	return collate.New(language.BrazilianPortuguese, collate.Numeric, collate.Loose)
}

// ---------------------------------------------------------------- pedido

type queryFilters struct {
	search, category, brand, supplier string
	status, dimensions, stock         string
	storeIDs                          []string
	minPrice, maxPrice                *float64
}

type queryRequest struct {
	source         string
	columns        []string
	filters        queryFilters
	sortColumn     string
	sortDescending bool
	page, pageSize int
}

// parseQueryRequest reproduz o querySchema do mock (z.discriminatedUnion de
// objetos estritos): chave desconhecida, null, tipo errado ou valor fora do
// enum invalidam o pedido.
func parseQueryRequest(data []byte) (queryRequest, bool) {
	var req queryRequest
	var top map[string]json.RawMessage
	if json.Unmarshal(data, &top) != nil || top == nil {
		return req, false
	}
	if !queryJSONString(top["source"], &req.source) || querySourceColumns[req.source] == nil {
		return req, false
	}
	for key := range top {
		if !slices.Contains([]string{"source", "columns", "filters", "sort", "page", "pageSize"}, key) {
			return req, false
		}
	}

	var columns []json.RawMessage
	if raw, ok := top["columns"]; !ok || isJSONNull(raw) || json.Unmarshal(raw, &columns) != nil ||
		len(columns) < 1 || len(columns) > len(queryColumnNames) {
		return req, false
	}
	req.columns = make([]string, len(columns))
	for i, raw := range columns {
		if !queryJSONString(raw, &req.columns[i]) || !slices.Contains(queryColumnNames, req.columns[i]) {
			return req, false
		}
	}

	sort, ok := queryJSONObject(top["sort"], "column", "direction")
	var direction string
	if !ok || !queryJSONString(sort["column"], &req.sortColumn) || !slices.Contains(queryColumnNames, req.sortColumn) ||
		!queryJSONString(sort["direction"], &direction) || (direction != "asc" && direction != "desc") {
		return req, false
	}
	req.sortDescending = direction == "desc"

	page, ok := jsonSafeInteger(top["page"])
	if !ok || page < 1 {
		return req, false
	}
	pageSize, ok := jsonSafeInteger(top["pageSize"])
	if !ok || pageSize < 1 || pageSize > 100 {
		return req, false
	}
	req.page, req.pageSize = int(page), int(pageSize)

	allowed := []string{"search", "category", "brand", "status", "supplier", "dimensions"}
	if req.source == "assortment" {
		allowed = []string{"search", "category", "brand", "status", "storeIds", "stock", "minPrice", "maxPrice"}
	}
	filters, ok := queryJSONObject(top["filters"], allowed...)
	if !ok {
		return req, false
	}
	f := &req.filters
	texts := map[string]*string{"search": &f.search, "category": &f.category, "brand": &f.brand, "supplier": &f.supplier}
	enums := map[string]struct {
		dst    *string
		values []string
	}{
		"status":     {&f.status, []string{"active", "inactive"}},
		"dimensions": {&f.dimensions, []string{"complete", "missing"}},
		"stock":      {&f.stock, []string{"in_stock", "out_of_stock"}},
	}
	for key, raw := range filters {
		switch {
		case texts[key] != nil:
			// queryText: z.string().trim().min(1).max(200)
			var value string
			if !queryJSONString(raw, &value) {
				return req, false
			}
			value = importTrim(value)
			if n := importTextLength(value); n < 1 || n > 200 {
				return req, false
			}
			*texts[key] = value
		case enums[key].dst != nil:
			enum := enums[key]
			if !queryJSONString(raw, enum.dst) || !slices.Contains(enum.values, *enum.dst) {
				return req, false
			}
		case key == "storeIds":
			var ids []json.RawMessage
			if isJSONNull(raw) || json.Unmarshal(raw, &ids) != nil {
				return req, false
			}
			f.storeIDs = make([]string, len(ids))
			for i, id := range ids {
				if !queryJSONString(id, &f.storeIDs[i]) || f.storeIDs[i] == "" {
					return req, false
				}
			}
		default: // minPrice, maxPrice: z.number().finite().nonnegative()
			var value float64
			if isJSONNull(raw) || json.Unmarshal(raw, &value) != nil || value < 0 {
				return req, false
			}
			if key == "minPrice" {
				f.minPrice = &value
			} else {
				f.maxPrice = &value
			}
		}
	}
	return req, true
}

func queryJSONString(raw json.RawMessage, dst *string) bool {
	return len(raw) > 0 && !isJSONNull(raw) && json.Unmarshal(raw, dst) == nil
}

// queryJSONObject lê um objeto estrito: só as chaves permitidas.
func queryJSONObject(raw json.RawMessage, allowed ...string) (map[string]json.RawMessage, bool) {
	var object map[string]json.RawMessage
	if len(raw) == 0 || isJSONNull(raw) || json.Unmarshal(raw, &object) != nil {
		return nil, false
	}
	for key := range object {
		if !slices.Contains(allowed, key) {
			return nil, false
		}
	}
	return object, true
}

// queryColumnsValid confere a projeção e a ordenação contra as colunas da
// fonte, sem repetição.
func queryColumnsValid(req queryRequest) bool {
	available := querySourceColumns[req.source]
	if !slices.Contains(available, req.sortColumn) {
		return false
	}
	seen := map[string]bool{}
	for _, column := range req.columns {
		if !slices.Contains(available, column) || seen[column] {
			return false
		}
		seen[column] = true
	}
	return true
}

// ---------------------------------------------------------------- registros

// queryStore é a loja como as consultas a usam.
type queryStore struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

// queryAssortmentRow é um item do sortimento com a loja e o produto.
type queryAssortmentRow struct {
	StoreID       string  `gorm:"column:store_id"`
	ProductID     string  `gorm:"column:product_id"`
	Stock         int     `gorm:"column:stock"`
	Price         float64 `gorm:"column:price"`
	ItemActive    bool    `gorm:"column:item_active"`
	SKU           string  `gorm:"column:sku"`
	Name          string  `gorm:"column:name"`
	Category      string  `gorm:"column:category"`
	Unit          string  `gorm:"column:unit"`
	Brand         string  `gorm:"column:brand"`
	EAN           *string `gorm:"column:ean"`
	ProductActive bool    `gorm:"column:product_active"`
}

// queryRecord é o QueryRow do mock antes da projeção. Os valores são string,
// float64, int, bool, time.Time ou nil.
type queryRecord struct {
	id, productID, storeID string
	values                 map[string]any
}

func queryText(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func queryNumber(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

// catalogQueryRecords é o catalogRecord do mock.
func catalogQueryRecords(products []productRow) []queryRecord {
	records := make([]queryRecord, len(products))
	for i, p := range products {
		width, height, depth := p.Width, p.Height, p.Depth
		if width == nil || height == nil || depth == nil {
			width, height, depth = nil, nil, nil
		}
		records[i] = queryRecord{id: p.ID, productID: p.ID, values: map[string]any{
			"sku": p.SKU, "name": p.Name, "ean": queryText(p.EAN), "category": p.Category, "brand": p.Brand,
			"supplier": p.Supplier, "unit": p.Unit, "active": p.Active, "updatedAt": p.UpdatedAt,
			"width": queryNumber(width), "height": queryNumber(height), "depth": queryNumber(depth),
		}}
	}
	return records
}

// assortmentQueryRecords é o buildAssortment do mock: um registro por produto
// vinculado a uma loja visível.
func assortmentQueryRecords(items []queryAssortmentRow, stores []queryStore) []queryRecord {
	directory := make(map[string]queryStore, len(stores))
	for _, store := range stores {
		directory[store.ID] = store
	}
	records := make([]queryRecord, 0, len(items))
	for _, item := range items {
		store, ok := directory[item.StoreID]
		if !ok {
			continue
		}
		records = append(records, queryRecord{
			id: store.ID + ":" + item.ProductID, productID: item.ProductID, storeID: store.ID,
			values: map[string]any{
				"storeName": store.Name, "storeCode": store.Code, "sku": item.SKU, "name": item.Name,
				"category": item.Category, "unit": item.Unit, "stock": item.Stock, "price": item.Price,
				"active": item.ItemActive && item.ProductActive, "brand": item.Brand, "ean": queryText(item.EAN),
			},
		})
	}
	return records
}

// visibleQueryStores é o visibleStores do mock: as lojas da empresa na seleção
// do workspace e, quando houver, na lista explícita do filtro.
func visibleQueryStores(stores []queryStore, selected, explicit []string) []queryStore {
	visible := []queryStore{}
	for _, store := range stores {
		if (len(selected) == 0 || slices.Contains(selected, store.ID)) &&
			(len(explicit) == 0 || slices.Contains(explicit, store.ID)) {
			visible = append(visible, store)
		}
	}
	return visible
}

// ---------------------------------------------------------------- filtro, ordem e página

func queryNumeric(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case bool:
		if v {
			return 1
		}
		return 0
	}
	return math.NaN()
}

// matchQueryRecord é o matchRecord do mock. search já vem normalizada.
func matchQueryRecord(record queryRecord, f queryFilters, search string) bool {
	v := record.values
	if search != "" {
		found := false
		for _, key := range []string{"sku", "ean", "name"} {
			if text, ok := v[key].(string); ok && strings.Contains(normalize(text), search) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	same := func(key, want string) bool { text, _ := v[key].(string); return text == want }
	switch {
	case f.category != "" && !same("category", f.category),
		f.brand != "" && !same("brand", f.brand),
		f.supplier != "" && !same("supplier", f.supplier),
		f.status != "" && v["active"] != (f.status == "active"),
		f.dimensions != "" && (v["width"] != nil) != (f.dimensions == "complete"),
		f.stock != "" && (queryNumeric(v["stock"]) > 0) != (f.stock == "in_stock"),
		f.minPrice != nil && queryNumeric(v["price"]) < *f.minPrice,
		f.maxPrice != nil && queryNumeric(v["price"]) > *f.maxPrice:
		return false
	}
	return true
}

// compareQueryRecords é o orderRecords do mock: ausentes sempre no fim,
// desempate pela chave do registro (estável, independente da direção), datas
// em milissegundos, números e booleanos pelo valor e textos pelo collator.
func compareQueryRecords(collator *collate.Collator, column string, descending bool, left, right queryRecord) int {
	a, b := left.values[column], right.values[column]
	tie := strings.Compare(left.id, right.id)
	if a == nil {
		if b == nil {
			return tie
		}
		return 1
	}
	if b == nil {
		return -1
	}
	order := 0
	switch x := a.(type) {
	case time.Time:
		y, _ := b.(time.Time)
		order = compareNumbers(float64(x.UnixMilli()), float64(y.UnixMilli()))
	case string:
		y, _ := b.(string)
		order = collator.CompareString(x, y)
	default:
		order = compareNumbers(queryNumeric(a), queryNumeric(b))
	}
	if order == 0 {
		return tie
	}
	if descending {
		return -order
	}
	return order
}

func compareNumbers(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// QueryRow é o QueryRow do contrato, já projetado.
type QueryRow struct {
	ID        string      `json:"id"`
	ProductID string      `json:"productId"`
	StoreID   string      `json:"storeId,omitempty"`
	Values    queryValues `json:"values"`
}

// queryValues escreve as colunas pedidas na ordem do pedido, como o
// Object.fromEntries do mock.
type queryValues struct {
	columns []string
	values  map[string]any
}

func (q queryValues) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, column := range q.columns {
		if i > 0 {
			buf.WriteByte(',')
		}
		key, _ := json.Marshal(column)
		buf.Write(key)
		buf.WriteByte(':')
		value := q.values[column]
		if at, ok := value.(time.Time); ok {
			value = at.UTC().Format("2006-01-02T15:04:05.000Z") // Date.toISOString()
		}
		data, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		buf.Write(data)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// queryPage filtra, ordena, pagina e projeta. Página além da última devolve a
// última; resultado vazio devolve a página 1.
func queryPage(req queryRequest, records []queryRecord) Page[QueryRow] {
	search := normalize(req.filters.search)
	filtered := make([]queryRecord, 0, len(records))
	for _, record := range records {
		if matchQueryRecord(record, req.filters, search) {
			filtered = append(filtered, record)
		}
	}
	collator := queryCollator()
	slices.SortStableFunc(filtered, func(a, b queryRecord) int {
		return compareQueryRecords(collator, req.sortColumn, req.sortDescending, a, b)
	})
	last := max(1, (len(filtered)+req.pageSize-1)/req.pageSize)
	page := min(req.page, last)
	start := min((page-1)*req.pageSize, len(filtered))
	end := min(start+req.pageSize, len(filtered))
	items := make([]QueryRow, 0, end-start)
	for _, record := range filtered[start:end] {
		items = append(items, QueryRow{
			ID: record.id, ProductID: record.productID, StoreID: record.storeID,
			Values: queryValues{columns: req.columns, values: record.values},
		})
	}
	return Page[QueryRow]{Items: items, Total: int64(len(filtered)), Page: page, PageSize: req.pageSize}
}

// QueryOptions é o QueryOptions do contrato.
type QueryOptions struct {
	Categories []string     `json:"categories"`
	Brands     []string     `json:"brands"`
	Suppliers  []string     `json:"suppliers"`
	Stores     []queryStore `json:"stores"`
}

// queryOptionsFor monta as opções dos filtros a partir dos registros da fonte:
// rótulos distintos e lojas ordenados pelo collator (estável).
func queryOptionsFor(records []queryRecord, stores []queryStore) QueryOptions {
	collator := queryCollator()
	labels := func(key string) []string {
		out := []string{}
		seen := map[string]bool{}
		for _, record := range records {
			if text, ok := record.values[key].(string); ok && !seen[text] {
				seen[text] = true
				out = append(out, text)
			}
		}
		slices.SortStableFunc(out, collator.CompareString)
		return out
	}
	sorted := append([]queryStore{}, stores...)
	slices.SortStableFunc(sorted, func(a, b queryStore) int { return collator.CompareString(a.Name, b.Name) })
	return QueryOptions{
		Categories: labels("category"), Brands: labels("brand"), Suppliers: labels("supplier"), Stores: sorted,
	}
}

// ---------------------------------------------------------------- handlers

func (a *API) queryStores(r *http.Request, companyID string) ([]queryStore, error) {
	stores := []queryStore{}
	if err := a.db.WithContext(r.Context()).Raw(
		"SELECT id, name, code FROM stores WHERE company_id = ? ORDER BY seq DESC", companyID,
	).Scan(&stores).Error; err != nil {
		return nil, internal("listar lojas", err)
	}
	return stores, nil
}

// queryRecords lê os registros da fonte. O catálogo é da empresa inteira; o
// sortimento fica restrito às lojas visíveis.
func (a *API) queryRecords(r *http.Request, companyID, source string, visible []queryStore) ([]queryRecord, error) {
	db := a.db.WithContext(r.Context())
	if source == "products" {
		var products []productRow
		if err := db.Where("company_id = ?", companyID).Order("seq DESC").Find(&products).Error; err != nil {
			return nil, internal("listar produtos", err)
		}
		return catalogQueryRecords(products), nil
	}
	if len(visible) == 0 {
		return []queryRecord{}, nil
	}
	ids := make([]string, len(visible))
	for i, store := range visible {
		ids[i] = store.ID
	}
	var items []queryAssortmentRow
	if err := db.Raw(`
		SELECT a.store_id, a.product_id, a.stock, a.price, a.active AS item_active,
		       p.sku, p.name, p.category, p.unit, p.brand, p.ean, p.active AS product_active
		FROM assortment a
		JOIN products p ON p.id = a.product_id AND p.company_id = a.company_id
		WHERE a.company_id = ? AND a.store_id IN ?
		ORDER BY a.seq`, companyID, ids).Scan(&items).Error; err != nil {
		return nil, internal("listar sortimento", err)
	}
	return assortmentQueryRecords(items, visible), nil
}

func (a *API) queryOptions(w http.ResponseWriter, r *http.Request) error {
	scope := scopeFrom(r.Context())
	source := r.URL.Query().Get("source")
	if querySourceColumns[source] == nil {
		return errInvalid("INVALID_QUERY_SOURCE", "Selecione Produtos ou Sortimento.")
	}
	visible := []queryStore{}
	if source == "assortment" {
		if err := scope.Require(PermStoreView); err != nil {
			return err
		}
		stores, err := a.queryStores(r, scope.CompanyID)
		if err != nil {
			return err
		}
		visible = visibleQueryStores(stores, scope.StoreIDs, nil)
	}
	records, err := a.queryRecords(r, scope.CompanyID, source, visible)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, queryOptionsFor(records, visible))
}

func (a *API) runQuery(w http.ResponseWriter, r *http.Request) error {
	scope := scopeFrom(r.Context())
	const invalidQuery = "Revise a fonte, os filtros e a paginação da consulta."
	var body json.RawMessage
	if err := decode(r, &body); err != nil {
		return invalidBody(err, "INVALID_QUERY", invalidQuery)
	}
	req, ok := parseQueryRequest(body)
	if !ok {
		return errInvalid("INVALID_QUERY", invalidQuery)
	}
	assortment := req.source == "assortment"
	if assortment {
		if err := scope.Require(PermStoreView); err != nil {
			return err
		}
	}
	if !queryColumnsValid(req) {
		return errInvalid("INVALID_QUERY_COLUMNS", "Selecione colunas válidas e sem repetição para esta fonte.")
	}
	var visible []queryStore
	if assortment {
		stores, err := a.queryStores(r, scope.CompanyID)
		if err != nil {
			return err
		}
		for _, id := range req.filters.storeIDs {
			if !slices.ContainsFunc(stores, func(s queryStore) bool { return s.ID == id }) {
				return errInvalid("INVALID_QUERY_STORES", "Selecione apenas lojas disponíveis na empresa ativa.")
			}
		}
		if f := req.filters; f.minPrice != nil && f.maxPrice != nil && *f.minPrice > *f.maxPrice {
			return errInvalid("INVALID_QUERY_PRICE", "O preço mínimo deve ser menor ou igual ao máximo.")
		}
		visible = visibleQueryStores(stores, scope.StoreIDs, req.filters.storeIDs)
	}
	records, err := a.queryRecords(r, scope.CompanyID, req.source, visible)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, queryPage(req, records))
}
