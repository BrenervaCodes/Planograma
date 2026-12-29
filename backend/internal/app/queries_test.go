package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Regras de src/mocks/query-handlers.ts sem banco: esquema do pedido, filtros,
// ordenação, paginação e projeção. Os casos com dados de demonstração estão em
// queries_integration_test.go.

func parseQueryBody(t *testing.T, body string) (queryRequest, bool) {
	t.Helper()
	return parseQueryRequest([]byte(body))
}

func TestParseQueryRequest_EsquemaEstritoPorFonte(t *testing.T) {
	req, ok := parseQueryBody(t, `{"source":"assortment","columns":["storeName","price"],"filters":{"search":"  cola ","storeIds":["s1"],
		"stock":"in_stock","minPrice":0,"maxPrice":45.5,"status":"active"},"sort":{"column":"price","direction":"desc"},"page":2,"pageSize":100}`)
	require.True(t, ok)
	assert.Equal(t, "cola", req.filters.search, "o texto chega aparado")
	assert.Equal(t, []string{"s1"}, req.filters.storeIDs)
	assert.Equal(t, 45.5, *req.filters.maxPrice)
	assert.True(t, req.sortDescending)
	assert.Equal(t, [2]int{2, 100}, [2]int{req.page, req.pageSize})

	base := `"columns":["sku"],"sort":{"column":"sku","direction":"asc"},"page":1,"pageSize":10`
	for name, body := range map[string]string{
		"fonte inválida":           `{"source":"Produtos",` + base + `,"filters":{}}`,
		"sem filtros":              `{"source":"products",` + base + `}`,
		"chave extra":              `{"source":"products",` + base + `,"filters":{},"extra":1}`,
		"filtro de outra fonte":    `{"source":"products",` + base + `,"filters":{"stock":"in_stock"}}`,
		"loja nos produtos":        `{"source":"products",` + base + `,"filters":{"storeIds":[]}}`,
		"fornecedor no sortimento": `{"source":"assortment",` + base + `,"filters":{"supplier":"x"}}`,
		"texto só com espaços":     `{"source":"products",` + base + `,"filters":{"search":"   "}}`,
		"texto longo":              `{"source":"products",` + base + `,"filters":{"brand":"` + queryRepeat("x", 201) + `"}}`,
		"null em opcional":         `{"source":"products",` + base + `,"filters":{"category":null}}`,
		"enum desconhecido":        `{"source":"products",` + base + `,"filters":{"dimensions":"all"}}`,
		"loja vazia":               `{"source":"assortment",` + base + `,"filters":{"storeIds":[""]}}`,
		"preço negativo":           `{"source":"assortment",` + base + `,"filters":{"minPrice":-1}}`,
		"preço como texto":         `{"source":"assortment",` + base + `,"filters":{"maxPrice":"10"}}`,
		"coluna desconhecida":      `{"source":"products","columns":["preco"],"sort":{"column":"sku","direction":"asc"},"page":1,"pageSize":10,"filters":{}}`,
		"sem colunas":              `{"source":"products","columns":[],"sort":{"column":"sku","direction":"asc"},"page":1,"pageSize":10,"filters":{}}`,
		"direção inválida":         `{"source":"products","columns":["sku"],"sort":{"column":"sku","direction":"up"},"page":1,"pageSize":10,"filters":{}}`,
		"ordenação com extra":      `{"source":"products","columns":["sku"],"sort":{"column":"sku","direction":"asc","x":1},"page":1,"pageSize":10,"filters":{}}`,
		"página zero":              `{"source":"products","columns":["sku"],"sort":{"column":"sku","direction":"asc"},"page":0,"pageSize":10,"filters":{}}`,
		"página fracionária":       `{"source":"products","columns":["sku"],"sort":{"column":"sku","direction":"asc"},"page":1.5,"pageSize":10,"filters":{}}`,
		"página acima de 100":      `{"source":"products","columns":["sku"],"sort":{"column":"sku","direction":"asc"},"page":1,"pageSize":101,"filters":{}}`,
		"corpo nulo":               `null`,
		"lista":                    `[]`,
	} {
		_, ok := parseQueryBody(t, body)
		assert.False(t, ok, name)
	}
	// Repetição e coluna de outra fonte passam no esquema e caem na checagem
	// das colunas (INVALID_QUERY_COLUMNS).
	for _, body := range []string{
		`{"source":"products","columns":["price"],"sort":{"column":"sku","direction":"asc"},"page":1,"pageSize":10,"filters":{}}`,
		`{"source":"products","columns":["sku","sku"],"sort":{"column":"sku","direction":"asc"},"page":1,"pageSize":10,"filters":{}}`,
		`{"source":"products","columns":["sku"],"sort":{"column":"stock","direction":"asc"},"page":1,"pageSize":10,"filters":{}}`,
	} {
		req, ok := parseQueryBody(t, body)
		require.True(t, ok, body)
		assert.False(t, queryColumnsValid(req), body)
	}
}

func queryRepeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}

func queryProducts() []productRow {
	at := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	dims := func(w float64) (*float64, *float64, *float64) { h, d := 100.0, 50.0; return &w, &h, &d }
	ean := "7891000100103"
	rows := []productRow{
		{ID: "b", SKU: "item 10", Name: "Café", Category: "Cafés", Brand: "Serra", Supplier: "Coop", Unit: "un", Active: true, UpdatedAt: at},
		{ID: "a", SKU: "item 2", Name: "cafe", Category: "Cafés", Brand: "serra", Supplier: "Coop", Unit: "kg", Active: false, UpdatedAt: at.Add(400 * time.Microsecond)},
		{ID: "c", SKU: "Água", Name: "Água mineral", Category: "Bebidas", Brand: "Fonte", Supplier: "Dist", Unit: "l", EAN: &ean, Active: true, UpdatedAt: at.Add(-time.Hour)},
		{ID: "d", SKU: "agua 2", Name: "Água com gás", Category: "Bebidas", Brand: "Fonte", Supplier: "Dist", Unit: "l", Active: true, UpdatedAt: at.Add(time.Hour)},
	}
	rows[0].Width, rows[0].Height, rows[0].Depth = dims(80)
	rows[2].Width, rows[2].Height, rows[2].Depth = dims(102.5)
	return rows
}

func queryPageIDs(page Page[QueryRow]) []string {
	ids := make([]string, len(page.Items))
	for i, item := range page.Items {
		ids[i] = item.ID
	}
	return ids
}

func runQueryBody(t *testing.T, body string, records []queryRecord) Page[QueryRow] {
	t.Helper()
	req, ok := parseQueryBody(t, body)
	require.True(t, ok, body)
	require.True(t, queryColumnsValid(req), body)
	return queryPage(req, records)
}

func TestQueryPage_OrdenaAntesDeProjetarEPaginar(t *testing.T) {
	records := catalogQueryRecords(queryProducts())
	body := func(column, direction string, page, size int) string {
		data, _ := json.Marshal(map[string]any{
			"source": "products", "columns": []string{"sku"}, "filters": map[string]any{},
			"sort": map[string]string{"column": column, "direction": direction}, "page": page, "pageSize": size,
		})
		return string(data)
	}

	// Números ausentes ficam no fim nas duas direções.
	assert.Equal(t, []string{"c", "b", "a", "d"}, queryPageIDs(runQueryBody(t, body("width", "desc", 1, 10), records)))
	assert.Equal(t, []string{"b", "c", "a", "d"}, queryPageIDs(runQueryBody(t, body("width", "asc", 1, 10), records)))
	// Collator: números pelo valor, sem acento e caixa; o desempate é pela chave.
	assert.Equal(t, []string{"c", "d", "a", "b"}, queryPageIDs(runQueryBody(t, body("sku", "asc", 1, 10), records)))
	assert.Equal(t, []string{"d", "c", "a", "b"}, queryPageIDs(runQueryBody(t, body("name", "asc", 1, 10), records)),
		"Café e cafe empatam e saem pela chave")
	assert.Equal(t, []string{"a", "b", "c", "d"}, queryPageIDs(runQueryBody(t, body("name", "desc", 1, 10), records)),
		"o desempate não inverte com a direção")
	assert.Equal(t, []string{"c", "d"}, queryPageIDs(runQueryBody(t, body("name", "desc", 2, 2), records)))
	// Datas em milissegundos: 400 µs de diferença empatam.
	assert.Equal(t, []string{"d", "a", "b", "c"}, queryPageIDs(runQueryBody(t, body("updatedAt", "desc", 1, 10), records)))
	// Booleanos como números.
	assert.Equal(t, []string{"a", "b", "c", "d"}, queryPageIDs(runQueryBody(t, body("active", "asc", 1, 10), records)))

	// Página além da última devolve a última; vazio devolve a página 1.
	last := runQueryBody(t, body("sku", "asc", 500, 3), records)
	assert.Equal(t, 2, last.Page)
	assert.Equal(t, []string{"b"}, queryPageIDs(last))
	empty := runQueryBody(t, `{"source":"products","columns":["sku"],"filters":{"search":"nada"},"sort":{"column":"sku","direction":"asc"},"page":7,"pageSize":10}`, records)
	assert.Equal(t, Page[QueryRow]{Items: []QueryRow{}, Total: 0, Page: 1, PageSize: 10}, empty)
}

func TestQueryPage_FiltraEProjetaSoAsColunasPedidas(t *testing.T) {
	records := catalogQueryRecords(queryProducts())
	page := runQueryBody(t, `{"source":"products","columns":["width","sku","ean","updatedAt"],"filters":{"search":"AGUA","category":"Bebidas",
		"status":"active","dimensions":"complete","brand":"Fonte","supplier":"Dist"},"sort":{"column":"sku","direction":"asc"},"page":1,"pageSize":10}`, records)
	require.Len(t, page.Items, 1)
	data, err := json.Marshal(page.Items[0])
	require.NoError(t, err)
	assert.Equal(t, `{"id":"c","productId":"c","values":{"width":102.5,"sku":"Água","ean":"7891000100103","updatedAt":"2026-03-01T11:00:00.000Z"}}`, string(data))

	// A busca cobre SKU, GTIN e nome.
	assert.Equal(t, []string{"c"}, queryPageIDs(runQueryBody(t, `{"source":"products","columns":["sku"],"filters":{"search":"0100103"},
		"sort":{"column":"sku","direction":"asc"},"page":1,"pageSize":10}`, records)))
	assert.Equal(t, []string{"b", "a"}, queryPageIDs(runQueryBody(t, `{"source":"products","columns":["sku"],"filters":{"search":"CAFÉ"},
		"sort":{"column":"sku","direction":"desc"},"page":1,"pageSize":10}`, records)), "item 10 vem antes de item 2 na ordem decrescente")
	// Categoria e marca comparam o texto exato.
	assert.Empty(t, runQueryBody(t, `{"source":"products","columns":["sku"],"filters":{"category":"cafés"},
		"sort":{"column":"sku","direction":"asc"},"page":1,"pageSize":10}`, records).Items)
}

func TestQueryAssortment_LojasVisiveisEstoqueEPreco(t *testing.T) {
	stores := []queryStore{{ID: "s1", Name: "Horizonte Paulista", Code: "HO-001"}, {ID: "s2", Name: "Horizonte Batel", Code: "HO-002"}, {ID: "s3", Name: "Aurora", Code: "AU-001"}}
	visible := visibleQueryStores(stores, []string{"s1", "s2"}, []string{"s2", "s3"})
	assert.Equal(t, []queryStore{stores[1]}, visible, "interseção da seleção com o filtro")
	assert.Equal(t, stores, visibleQueryStores(stores, nil, []string{}))

	items := []queryAssortmentRow{
		{StoreID: "s2", ProductID: "p1", Stock: 3, Price: 10, ItemActive: true, SKU: "1", Name: "A", ProductActive: false},
		{StoreID: "s2", ProductID: "p2", Stock: 0, Price: 20, ItemActive: true, SKU: "2", Name: "B", ProductActive: true},
		{StoreID: "s2", ProductID: "p3", Stock: 5, Price: 45.99, ItemActive: true, SKU: "3", Name: "C", ProductActive: true},
		{StoreID: "s1", ProductID: "p1", Stock: 9, Price: 15, ItemActive: true, SKU: "1", Name: "A", ProductActive: true},
	}
	records := assortmentQueryRecords(items, visible)
	require.Len(t, records, 3, "itens de lojas fora da visão ficam de fora")
	page := runQueryBody(t, `{"source":"assortment","columns":["storeName","stock","price","active"],"filters":{"stock":"in_stock","minPrice":5,"maxPrice":45},
		"sort":{"column":"price","direction":"desc"},"page":1,"pageSize":10}`, records)
	require.Len(t, page.Items, 1)
	data, err := json.Marshal(page.Items[0])
	require.NoError(t, err)
	assert.Equal(t, `{"id":"s2:p1","productId":"p1","storeId":"s2","values":{"storeName":"Horizonte Batel","stock":3,"price":10,"active":false}}`, string(data),
		"ativo no sortimento exige item e produto ativos")
}

func TestQueryOptionsFor_RotulosDistintosOrdenados(t *testing.T) {
	options := queryOptionsFor(catalogQueryRecords(queryProducts()), []queryStore{})
	assert.Equal(t, []string{"Bebidas", "Cafés"}, options.Categories)
	assert.Equal(t, []string{"Fonte", "Serra", "serra"}, options.Brands, "Serra e serra empatam e mantêm a ordem de chegada")
	assert.Equal(t, []string{"Coop", "Dist"}, options.Suppliers)
	assert.Equal(t, []queryStore{}, options.Stores)

	stores := []queryStore{{ID: "2", Name: "Loja 10"}, {ID: "1", Name: "loja 9"}, {ID: "3", Name: "Água"}}
	assortment := queryOptionsFor(nil, stores)
	assert.Equal(t, []string{"3", "1", "2"}, []string{assortment.Stores[0].ID, assortment.Stores[1].ID, assortment.Stores[2].ID})
	assert.Equal(t, []string{}, assortment.Suppliers)
}
