//go:build integration

package app

import (
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Central de consultas contra o Postgres com os dados de demonstração. Os
// cenários seguem src/tests/queries.test.ts.

// queryResult é a Page<QueryRow> como o frontend lê.
type queryResult struct {
	Items []struct {
		ID        string         `json:"id"`
		ProductID string         `json:"productId"`
		StoreID   *string        `json:"storeId"`
		Values    map[string]any `json:"values"`
	} `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
}

func productQuery(columns []string, filters map[string]any, column, direction string, page, pageSize int) map[string]any {
	return map[string]any{
		"source": "products", "columns": columns, "filters": filters,
		"sort": map[string]string{"column": column, "direction": direction}, "page": page, "pageSize": pageSize,
	}
}

func assortmentQuery(filters map[string]any, pageSize int) map[string]any {
	return map[string]any{
		"source": "assortment", "columns": []string{"storeName", "sku", "stock", "price"}, "filters": filters,
		"sort": map[string]string{"column": "price", "direction": "desc"}, "page": 1, "pageSize": pageSize,
	}
}

func (c *client) runQuery(path string, body map[string]any) (int, queryResult, []byte) {
	c.t.Helper()
	var result queryResult
	status, data := c.do(http.MethodPost, path, body)
	if status == http.StatusOK {
		require.NoError(c.t, json.Unmarshal(data, &result), "%s", data)
	}
	return status, result, data
}

func TestQueries_FiltrosDeProdutoEProjecao(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	status, result, data := c.runQuery("/api/queries/run", productQuery([]string{"sku", "name"}, map[string]any{
		"search": "cola zero", "category": "Refrigerantes", "brand": "Boa Fonte",
		"supplier": "Distribuidora Boa Fonte", "status": "inactive", "dimensions": "missing",
	}, "sku", "asc", 1, 10))
	require.Equal(t, http.StatusOK, status, "%s", data)
	require.EqualValues(t, 1, result.Total)
	assert.Equal(t, map[string]any{"sku": "010033", "name": "Cola zero 2 L"}, result.Items[0].Values)
	assert.Nil(t, result.Items[0].StoreID, "produto não tem storeId")
	assert.Contains(t, string(data), `"values":{"sku":"010033","name":"Cola zero 2 L"}`, "colunas na ordem pedida")

	var gtin string
	require.NoError(t, ta.DB().Raw("SELECT ean FROM products WHERE id = ?", result.Items[0].ProductID).Scan(&gtin).Error)
	require.NotEmpty(t, gtin)
	status, byGTIN, _ := c.runQuery("/api/queries/run", productQuery([]string{"ean"}, map[string]any{"search": gtin}, "sku", "asc", 1, 10))
	require.Equal(t, http.StatusOK, status)
	require.Len(t, byGTIN.Items, 1)
	assert.Equal(t, map[string]any{"ean": gtin}, byGTIN.Items[0].Values)

	// A central do e2e: 12 refrigerantes, 10 por página.
	_, refrigerantes, _ := c.runQuery("/api/queries/run", productQuery([]string{"sku", "updatedAt"}, map[string]any{"category": "Refrigerantes"}, "name", "desc", 1, 10))
	assert.EqualValues(t, 12, refrigerantes.Total)
	assert.Len(t, refrigerantes.Items, 10)
	updatedAt, ok := refrigerantes.Items[0].Values["updatedAt"].(string)
	require.True(t, ok)
	_, err := time.Parse("2006-01-02T15:04:05.000Z", updatedAt)
	assert.NoError(t, err, "data no formato de Date.toISOString()")
}

func TestQueries_OrdemPaginacaoEAusentesNoFim(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	status, full, _ := c.runQuery("/api/queries/run", productQuery([]string{"sku", "width"}, map[string]any{}, "width", "desc", 1, 100))
	require.Equal(t, http.StatusOK, status)
	require.Greater(t, full.Total, int64(10))
	require.Len(t, full.Items, int(full.Total))
	var widths []float64
	for _, item := range full.Items {
		if width, ok := item.Values["width"].(float64); ok {
			widths = append(widths, width)
		}
	}
	assert.True(t, sort.SliceIsSorted(widths, func(i, j int) bool { return widths[i] > widths[j] }))
	assert.Nil(t, full.Items[len(full.Items)-1].Values["width"], "dimensões ausentes ficam no fim")
	assert.Contains(t, full.Items[len(full.Items)-1].Values, "width", "coluna pedida volta como null")

	_, second, _ := c.runQuery("/api/queries/run", productQuery([]string{"sku"}, map[string]any{}, "width", "desc", 2, 5))
	assert.Equal(t, full.Total, second.Total)
	ids := func(r queryResult) []string {
		out := []string{}
		for _, item := range r.Items {
			out = append(out, item.ID)
		}
		return out
	}
	assert.Equal(t, ids(full)[5:10], ids(second), "a ordenação usa coluna fora da projeção")
	for _, item := range second.Items {
		assert.NotContains(t, item.Values, "width")
	}
	_, last, _ := c.runQuery("/api/queries/run", productQuery([]string{"sku"}, map[string]any{}, "width", "desc", 500, 5))
	assert.Equal(t, int(math.Ceil(float64(full.Total)/5)), last.Page)
}

func TestQueries_SortimentoNaInterseccaoDeLojas(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	restricted := "?storeId=horizonte-loja-1&storeId=horizonte-loja-2"

	var options QueryOptions
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/queries/options"+restricted+"&source=assortment", nil, &options))
	storeIDs := []string{}
	for _, store := range options.Stores {
		storeIDs = append(storeIDs, store.ID)
	}
	slices.Sort(storeIDs)
	assert.Equal(t, []string{"horizonte-loja-1", "horizonte-loja-2"}, storeIDs)
	assert.NotEmpty(t, options.Categories)
	assert.Empty(t, options.Suppliers, "o sortimento não tem fornecedor")

	status, result, data := c.runQuery("/api/queries/run"+restricted, assortmentQuery(map[string]any{
		"storeIds": []string{"horizonte-loja-2", "horizonte-loja-3"}, "minPrice": 5, "maxPrice": 45, "stock": "in_stock",
	}, 100))
	require.Equal(t, http.StatusOK, status, "%s", data)
	assert.Greater(t, result.Total, int64(1))
	var prices []float64
	for _, item := range result.Items {
		require.NotNil(t, item.StoreID)
		assert.Equal(t, "horizonte-loja-2", *item.StoreID)
		assert.Equal(t, "horizonte-loja-2:"+item.ProductID, item.ID)
		assert.Greater(t, item.Values["stock"].(float64), 0.0)
		price := item.Values["price"].(float64)
		assert.True(t, price >= 5 && price <= 45, "preço %v", price)
		prices = append(prices, price)
	}
	assert.True(t, sort.SliceIsSorted(prices, func(i, j int) bool { return prices[i] > prices[j] }))

	_, empty, _ := c.runQuery("/api/queries/run"+restricted, assortmentQuery(map[string]any{"storeIds": []string{"horizonte-loja-3"}}, 10))
	assert.EqualValues(t, 0, empty.Total)
	assert.Empty(t, empty.Items)
	assert.Equal(t, 1, empty.Page)

	_, scoped, _ := c.runQuery("/api/queries/run"+restricted, productQuery([]string{"sku"}, map[string]any{}, "sku", "asc", 1, 10))
	_, all, _ := c.runQuery("/api/queries/run", productQuery([]string{"sku"}, map[string]any{}, "sku", "asc", 1, 10))
	assert.Equal(t, all.Total, scoped.Total, "o catálogo não depende das lojas")
}

func TestQueries_RejeitaForaDoContrato(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	cases := []struct {
		body map[string]any
		code string
	}{
		{productQuery([]string{"price"}, map[string]any{}, "sku", "asc", 1, 10), "INVALID_QUERY_COLUMNS"},
		{productQuery([]string{"sku", "sku"}, map[string]any{}, "sku", "asc", 1, 10), "INVALID_QUERY_COLUMNS"},
		{productQuery([]string{"sku"}, map[string]any{"stock": "in_stock"}, "sku", "asc", 1, 10), "INVALID_QUERY"},
		{productQuery([]string{"sku"}, map[string]any{"search": "  "}, "sku", "asc", 1, 10), "INVALID_QUERY"},
		{productQuery([]string{"sku"}, map[string]any{}, "sku", "asc", 1, 101), "INVALID_QUERY"},
		{assortmentQuery(map[string]any{"minPrice": 20, "maxPrice": 10}, 10), "INVALID_QUERY_PRICE"},
		{assortmentQuery(map[string]any{"storeIds": []string{"aurora-loja-1"}}, 10), "INVALID_QUERY_STORES"},
	}
	for _, tc := range cases {
		status, _, data := c.runQuery("/api/queries/run", tc.body)
		assert.Equal(t, http.StatusUnprocessableEntity, status, "%v", tc.body)
		assert.Equal(t, tc.code, errorCode(t, data), "%v", tc.body)
	}
	status, data := c.do(http.MethodPost, "/api/queries/run", []byte(`{"source":`))
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "INVALID_QUERY", errorCode(t, data))
	for _, source := range []string{"", "Produtos", "products&source=assortment"} {
		status, data = c.do(http.MethodGet, "/api/queries/options?source="+source, nil)
		if source == "products&source=assortment" {
			assert.Equal(t, http.StatusOK, status, "vale o primeiro parâmetro")
			continue
		}
		assert.Equal(t, http.StatusUnprocessableEntity, status, source)
		assert.Equal(t, "INVALID_QUERY_SOURCE", errorCode(t, data))
	}
}

func TestQueries_CatalogoCompartilhadoEAutorizacao(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	db := ta.DB()

	product := productRow{
		ID: newID(), CompanyID: "horizonte", SKU: "000071", SKUKey: "000071", Name: "SKU de consulta",
		Category: "Cafés", Brand: "Safra nova", Supplier: "Fazenda", Unit: "un", Active: true, UpdatedAt: time.Now(),
	}
	require.NoError(t, db.Create(&product).Error)
	var options QueryOptions
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/queries/options?source=products", nil, &options))
	assert.Contains(t, options.Brands, "Safra nova")
	assert.True(t, slices.IsSortedFunc(options.Brands, queryCollator().CompareString))
	assert.Equal(t, []queryStore{}, options.Stores)
	_, result, _ := c.runQuery("/api/queries/run", productQuery([]string{"sku"}, map[string]any{"brand": "Safra nova"}, "sku", "asc", 1, 10))
	require.Len(t, result.Items, 1)
	assert.Equal(t, product.ID, result.Items[0].ProductID)

	// Sem STORE_VIEW, só a fonte de produtos.
	limited := ta.login(t, "planogramador@demo.prateleira.test")
	status, _ := limited.do(http.MethodGet, "/api/queries/options?source=products", nil)
	assert.Equal(t, http.StatusForbidden, status, "o planogramador não tem QUERY_VIEW")
	require.NoError(t, db.Exec(`UPDATE memberships SET permissions = '["QUERY_VIEW","PRODUCT_VIEW"]'
		WHERE company_id = 'horizonte' AND user_id = (SELECT id FROM users WHERE email = 'planogramador@demo.prateleira.test')`).Error)
	status, _, _ = limited.runQuery("/api/queries/run", productQuery([]string{"sku"}, map[string]any{}, "sku", "asc", 1, 10))
	assert.Equal(t, http.StatusOK, status)
	status, _, _ = limited.runQuery("/api/queries/run", assortmentQuery(map[string]any{}, 10))
	assert.Equal(t, http.StatusForbidden, status)
	status, _ = limited.do(http.MethodGet, "/api/queries/options?source=assortment", nil)
	assert.Equal(t, http.StatusForbidden, status)
	status, data := limited.do(http.MethodPost, "/api/queries/run", []byte(`{}`))
	assert.Equal(t, http.StatusUnprocessableEntity, status, "o esquema é conferido antes de STORE_VIEW")
	assert.Equal(t, "INVALID_QUERY", errorCode(t, data))

	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPost, "/api/auth/company", map[string]string{"companyId": "aurora"}, nil))
	status, _, _ = c.runQuery("/api/queries/run", productQuery([]string{"sku"}, map[string]any{}, "sku", "asc", 1, 10))
	assert.Equal(t, http.StatusForbidden, status, "cabeçalho de outra empresa")
	c.company = "aurora"
	status, _ = c.do(http.MethodGet, "/api/queries/options?source=assortment", nil)
	assert.Equal(t, http.StatusForbidden, status, "operadora no Aurora não tem QUERY_VIEW")
}
