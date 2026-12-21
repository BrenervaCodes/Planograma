//go:build integration

package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Módulo de operações contra o Postgres, com os dados de demonstração. As
// quantidades esperadas são as do mock (src/mocks/data.ts e operations-data.ts).

// opsExpectError confere status e error.code da resposta.
func opsExpectError(t *testing.T, c *client, method, path string, body any, status int, code string) {
	t.Helper()
	got, data := c.do(method, path, body)
	require.Equal(t, status, got, "%s %s: %s", method, path, data)
	assert.Equal(t, code, errorCode(t, data), "%s %s", method, path)
}

// opsErrorMessage lê error.message do envelope de erro.
func opsErrorMessage(t *testing.T, data []byte) string {
	t.Helper()
	var body struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(data, &body), "corpo: %s", data)
	return body.Error.Message
}

func TestClusters_ListaCriaEditaEVinculos(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	var page Page[Cluster]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/clusters", nil, &page))
	assert.EqualValues(t, 3, page.Total)
	require.Len(t, page.Items, 3)
	assert.Equal(t, []string{"horizonte-urban", "horizonte-compact", "horizonte-large"},
		[]string{page.Items[0].ID, page.Items[1].ID, page.Items[2].ID})
	assert.Equal(t, []string{
		"horizonte-loja-1", "horizonte-loja-4", "horizonte-loja-7", "horizonte-loja-10",
		"horizonte-loja-13", "horizonte-loja-16", "horizonte-loja-19", "horizonte-loja-22",
	}, page.Items[0].StoreIDs, "storeIds na ordem da lista de lojas")
	assert.Equal(t, 1, page.Items[0].Revision)

	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/clusters?search=COMPACTA", nil, &page))
	assert.EqualValues(t, 1, page.Total, "a busca cobre a descrição, sem acento nem caixa")
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/clusters?basis=size", nil, &page))
	require.Len(t, page.Items, 1)
	assert.Equal(t, "horizonte-large", page.Items[0].ID)

	var cluster Cluster
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/clusters/horizonte-compact", nil, &cluster))
	assert.Len(t, cluster.StoreIDs, 8)
	opsExpectError(t, c, http.MethodGet, "/api/clusters/aurora-urban", nil, http.StatusNotFound, "CLUSTER_NOT_FOUND")

	fields := map[string]any{
		"name": " Lojas de expansão ", "description": "Capital e Interior", "basis": "region",
		"storeIds": []string{"horizonte-loja-4", "horizonte-loja-1", "horizonte-loja-4"},
	}
	var created Cluster
	require.Equal(t, http.StatusCreated, c.doJSON(http.MethodPost, "/api/clusters", fields, &created))
	assert.Equal(t, "Lojas de expansão", created.Name)
	assert.Equal(t, 1, created.Revision)
	assert.Equal(t, []string{"horizonte-loja-1", "horizonte-loja-4"}, created.StoreIDs)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/clusters?pageSize=1", nil, &page))
	assert.Equal(t, created.ID, page.Items[0].ID, "cluster novo aparece no início")
	var store Store
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/stores/horizonte-loja-1", nil, &store))
	assert.Equal(t, []string{"horizonte-urban", created.ID}, store.ClusterIDs, "o vínculo novo entra no fim")

	for name, change := range map[string]map[string]any{
		"nome curto":           {"name": " X "},
		"critério inválido":    {"basis": "zona"},
		"sem lojas":            {"storeIds": nil},
		"loja vazia":           {"storeIds": []string{""}},
		"descrição com 501":    {"description": strings.Repeat("a", 501)},
		"nome com tipo errado": {"name": 12},
	} {
		body := map[string]any{"name": "Outro", "description": "", "basis": "custom", "storeIds": []string{}}
		for key, value := range change {
			body[key] = value
		}
		status, data := c.do(http.MethodPost, "/api/clusters", body)
		assert.Equal(t, http.StatusUnprocessableEntity, status, name)
		assert.Equal(t, "INVALID_CLUSTER", errorCode(t, data), name)
	}
	opsExpectError(t, c, http.MethodPost, "/api/clusters", []byte("{"), http.StatusUnprocessableEntity, "INVALID_CLUSTER")
	opsExpectError(t, c, http.MethodPost, "/api/clusters", map[string]any{
		"name": "URBANO", "description": "", "basis": "custom", "storeIds": []string{},
	}, http.StatusConflict, "DUPLICATE_CLUSTER_NAME")
	opsExpectError(t, c, http.MethodPost, "/api/clusters", map[string]any{
		"name": "Outro", "description": "", "basis": "custom", "storeIds": []string{"aurora-loja-1"},
	}, http.StatusUnprocessableEntity, "INVALID_CLUSTER_STORES")

	path := "/api/clusters/" + created.ID
	update := map[string]any{
		"name": "Expansão paulista", "description": "", "basis": "region",
		"storeIds": []string{"horizonte-loja-3", "horizonte-loja-1"},
	}
	opsExpectError(t, c, http.MethodPatch, path, update, http.StatusUnprocessableEntity, "INVALID_CLUSTER")
	update["revision"] = 2
	opsExpectError(t, c, http.MethodPatch, path, update, http.StatusConflict, "STALE_CLUSTER")
	update["revision"] = 1
	opsExpectError(t, c, http.MethodPatch, "/api/clusters/inexistente", update, http.StatusNotFound, "CLUSTER_NOT_FOUND")
	update["name"] = "grande FORMATO"
	opsExpectError(t, c, http.MethodPatch, path, update, http.StatusConflict, "DUPLICATE_CLUSTER_NAME")
	update["name"] = "Expansão paulista"
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, path, update, &cluster))
	assert.Equal(t, 2, cluster.Revision)
	assert.Equal(t, []string{"horizonte-loja-1", "horizonte-loja-3"}, cluster.StoreIDs)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/stores/horizonte-loja-4", nil, &store))
	assert.Equal(t, []string{"horizonte-urban"}, store.ClusterIDs, "vínculo removido")
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/stores/horizonte-loja-1", nil, &store))
	assert.Equal(t, []string{"horizonte-urban", created.ID}, store.ClusterIDs, "vínculo mantido conserva a posição")

	// O mesmo nome do próprio cluster é aceito; lista vazia desfaz a composição.
	update["revision"], update["storeIds"] = 2, []string{}
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, path, update, &cluster))
	assert.Equal(t, 3, cluster.Revision)
	assert.NotNil(t, cluster.StoreIDs)
	assert.Empty(t, cluster.StoreIDs)

	// Operador no Aurora consulta, mas não gerencia clusters.
	lucas := ta.login(t, "lucas@demo.prateleira.test")
	require.Equal(t, http.StatusOK, lucas.doJSON(http.MethodGet, "/api/clusters", nil, &page))
	assert.EqualValues(t, 3, page.Total)
	opsExpectError(t, lucas, http.MethodPost, "/api/clusters", fields, http.StatusForbidden, "FORBIDDEN")
}

// opsProductBody monta o ProductWrite a partir de um produto.
func opsProductBody(p Product) map[string]any {
	body := map[string]any{
		"sku": p.SKU, "ean": p.EAN, "name": p.Name, "category": p.Category, "brand": p.Brand,
		"supplier": p.Supplier, "unit": p.Unit, "dimensions": p.Dimensions, "active": p.Active,
	}
	return body
}

func TestProducts_FiltrosEGravacao(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	var page Page[Product]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/products?pageSize=2", nil, &page))
	assert.EqualValues(t, 84, page.Total)
	first := page.Items[0]
	assert.Equal(t, "horizonte-produto-101", first.ID)
	assert.Equal(t, "010001", first.SKU)
	require.NotNil(t, first.EAN)
	assert.Equal(t, "2000000001012", *first.EAN)
	assert.Equal(t, &Dimensions{Width: 58, Height: 115, Depth: 54}, first.Dimensions)

	count := func(query string) int64 {
		t.Helper()
		var p Page[Product]
		require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/products?"+query, nil, &p), query)
		return p.Total
	}
	assert.EqualValues(t, 1, count("identifier=010001"))
	assert.EqualValues(t, 1, count("identifier=%202000000001012%20"))
	assert.EqualValues(t, 1, count("status=inactive"), "só Cola zero 2 L nasce inativo")
	assert.EqualValues(t, 0, count("status=outro"))
	assert.EqualValues(t, 9, count("category=Caf%C3%A9s"))
	assert.EqualValues(t, 0, count("category=cafes"), "categoria é filtro exato")
	assert.EqualValues(t, 9, count("search=CAFE"))
	assert.EqualValues(t, 1, count("search=2000000001012"), "a busca cobre o GTIN")
	assert.EqualValues(t, 0, count("image=linked"))
	assert.EqualValues(t, 84, count("image=missing"))
	assert.EqualValues(t, 0, count("image=outro"))

	var product Product
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/products/horizonte-produto-133", nil, &product))
	assert.False(t, product.Active)
	assert.Nil(t, product.Dimensions)
	opsExpectError(t, c, http.MethodGet, "/api/products/aurora-produto-501", nil, http.StatusNotFound, "PRODUCT_NOT_FOUND")

	fields := map[string]any{
		"sku": " 000007 ", "ean": nil, "name": "Café da colheita 250 g", "category": "Cafés", "brand": "Colheita",
		"supplier": "Cooperativa Sul", "unit": "un", "dimensions": map[string]any{"width": 82, "height": 175, "depth": 52},
		"active": true,
	}
	var created Product
	require.Equal(t, http.StatusCreated, c.doJSON(http.MethodPost, "/api/products", fields, &created))
	assert.Equal(t, "000007", created.SKU)
	assert.Nil(t, created.EAN)
	assert.Nil(t, created.ImageID)
	assert.Equal(t, &Dimensions{Width: 82, Height: 175, Depth: 52}, created.Dimensions)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/products?pageSize=1", nil, &page))
	assert.Equal(t, created.ID, page.Items[0].ID, "produto novo aparece no início")

	with := func(changes map[string]any) map[string]any {
		body := map[string]any{}
		for key, value := range fields {
			body[key] = value
		}
		for key, value := range changes {
			body[key] = value
		}
		return body
	}
	opsExpectError(t, c, http.MethodPost, "/api/products", with(map[string]any{"sku": "010001"}), http.StatusConflict, "DUPLICATE_SKU")
	opsExpectError(t, c, http.MethodPost, "/api/products", with(map[string]any{"sku": "X-1", "ean": " 2000000001012 "}), http.StatusConflict, "DUPLICATE_GTIN")
	for name, changes := range map[string]map[string]any{
		"GTIN com dígito errado":   {"ean": "2000000001013"},
		"GTIN vazio":               {"ean": ""},
		"dimensão zero":            {"dimensions": map[string]any{"width": 0, "height": 175, "depth": 52}},
		"dimensão incompleta":      {"dimensions": map[string]any{"width": 82, "height": 175}},
		"dimensão acima do limite": {"dimensions": map[string]any{"width": 30000.01, "height": 175, "depth": 52}},
		"unidade inválida":         {"unit": "cx"},
		"SKU com 41 caracteres":    {"sku": "12345678901234567890123456789012345678901"},
		"imagem vazia":             {"imageId": ""},
		"ativo como texto":         {"active": "true"},
	} {
		status, data := c.do(http.MethodPost, "/api/products", with(changes))
		assert.Equal(t, http.StatusUnprocessableEntity, status, name)
		assert.Equal(t, "INVALID_PRODUCT", errorCode(t, data), name)
	}
	for _, key := range []string{"ean", "dimensions"} {
		body := with(nil)
		delete(body, key)
		opsExpectError(t, c, http.MethodPost, "/api/products", body, http.StatusUnprocessableEntity, "INVALID_PRODUCT")
	}
	opsExpectError(t, c, http.MethodPost, "/api/products", with(map[string]any{"category": "cafés"}),
		http.StatusUnprocessableEntity, "INVALID_PRODUCT_CATEGORY")

	// Imagens: só uma imagem ativa da própria empresa pode ser vinculada.
	for _, image := range []struct {
		id, company string
		active      bool
	}{{"img-ativa", "horizonte", true}, {"img-inativa", "horizonte", false}, {"img-aurora", "aurora", true}} {
		require.NoError(t, ta.DB().Exec(`INSERT INTO images (id, company_id, name, active, file_name, mime_type, size, storage_key, checksum)
			VALUES (?, ?, ?, ?, 'a.png', 'image/png', 10, ?, repeat('0', 64))`, image.id, image.company, image.id, image.active, image.id).Error)
	}
	opsExpectError(t, c, http.MethodPost, "/api/products", with(map[string]any{"sku": "X-2", "imageId": "img-inativa"}),
		http.StatusUnprocessableEntity, "IMAGE_UNAVAILABLE")
	opsExpectError(t, c, http.MethodPost, "/api/products", with(map[string]any{"sku": "X-2", "imageId": "img-aurora"}),
		http.StatusUnprocessableEntity, "IMAGE_UNAVAILABLE")
	var linked Product
	require.Equal(t, http.StatusCreated, c.doJSON(http.MethodPost, "/api/products", with(map[string]any{"sku": "X-2", "imageId": "img-ativa"}), &linked))
	require.NotNil(t, linked.ImageID)
	assert.Equal(t, "img-ativa", *linked.ImageID)
	assert.EqualValues(t, 1, count("image=linked"))

	body := opsProductBody(linked)
	body["name"] = "Café renomeado"
	var updated Product
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/products/"+linked.ID, body, &updated))
	require.NotNil(t, updated.ImageID, "imageId omitido preserva a imagem")
	assert.Equal(t, "Café renomeado", updated.Name)
	body["imageId"] = nil
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/products/"+linked.ID, body, &updated))
	assert.Nil(t, updated.ImageID, "imageId null remove a imagem")

	opsExpectError(t, c, http.MethodPatch, "/api/products/inexistente", body, http.StatusNotFound, "PRODUCT_NOT_FOUND")
	opsExpectError(t, c, http.MethodPatch, "/api/products/inexistente", map[string]any{}, http.StatusUnprocessableEntity, "INVALID_PRODUCT")

	// Categoria inativa: não serve para cadastro novo, mas o produto que já a usa
	// continua editável.
	require.NoError(t, ta.DB().Exec("UPDATE categories SET active = false WHERE company_id = 'horizonte' AND name = 'Biscoitos'").Error)
	opsExpectError(t, c, http.MethodPost, "/api/products", with(map[string]any{"sku": "X-3", "category": "Biscoitos"}),
		http.StatusUnprocessableEntity, "INVALID_PRODUCT_CATEGORY")
	var biscuit Product
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/products/horizonte-produto-301", nil, &biscuit))
	require.Equal(t, "Biscoitos", biscuit.Category)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/products/horizonte-produto-301", opsProductBody(biscuit), &updated))

	// IMAGE_VIEW só é exigida quando a imagem muda.
	require.NoError(t, ta.DB().Exec(`UPDATE memberships SET permissions = permissions - 'IMAGE_VIEW'
		WHERE company_id = 'horizonte' AND user_id = (SELECT id FROM users WHERE email = 'planogramador@demo.prateleira.test')`).Error)
	planner := ta.login(t, "planogramador@demo.prateleira.test")
	var cola Product
	require.Equal(t, http.StatusOK, planner.doJSON(http.MethodGet, "/api/products/horizonte-produto-101", nil, &cola))
	body = opsProductBody(cola)
	require.Equal(t, http.StatusOK, planner.doJSON(http.MethodPatch, "/api/products/horizonte-produto-101", body, &updated))
	body["imageId"] = nil
	require.Equal(t, http.StatusOK, planner.doJSON(http.MethodPatch, "/api/products/horizonte-produto-101", body, &updated))
	body["imageId"] = "img-ativa"
	opsExpectError(t, planner, http.MethodPatch, "/api/products/horizonte-produto-101", body, http.StatusForbidden, "FORBIDDEN")

	lucas := ta.login(t, "lucas@demo.prateleira.test")
	require.Equal(t, http.StatusOK, lucas.doJSON(http.MethodGet, "/api/products?pageSize=1", nil, &page))
	assert.EqualValues(t, 45, page.Total)
	opsExpectError(t, lucas, http.MethodPost, "/api/products", fields, http.StatusForbidden, "FORBIDDEN")
}

// opsFixtureBody monta o FixtureFields a partir de um modelo.
func opsFixtureBody(f Fixture) map[string]any {
	return map[string]any{
		"code": f.Code, "name": f.Name, "type": f.Type, "dimensions": f.Dimensions,
		"shelfCount": f.ShelfCount, "active": f.Active,
	}
}

func TestFixtures_CadastroGeometriaEConflitoDeDimensoes(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	status, data := c.do(http.MethodGet, "/api/fixtures", nil)
	require.Equal(t, http.StatusOK, status)
	var raw struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"total"`
	}
	require.NoError(t, json.Unmarshal(data, &raw))
	assert.Equal(t, 6, raw.Total)
	assert.Equal(t, "horizonte-equipamento-1", raw.Items[0]["id"])
	assert.NotContains(t, raw.Items[0], "geometryConfigured", "sem geometria, a chave fica ausente como no mock")
	assert.Equal(t, true, raw.Items[1]["geometryConfigured"])

	var page Page[Fixture]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/fixtures?search=GONDOLA", nil, &page))
	assert.EqualValues(t, 2, page.Total)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/fixtures?type=cooler", nil, &page))
	assert.EqualValues(t, 1, page.Total)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/fixtures?status=inactive", nil, &page))
	assert.EqualValues(t, 0, page.Total)

	// Modelo legado: a revisão é o updatedAt do JSON do modelo.
	status, data = c.do(http.MethodGet, "/api/fixtures/horizonte-equipamento-1", nil)
	require.Equal(t, http.StatusOK, status)
	var legacy struct {
		Fixture
		RawUpdatedAt string `json:"updatedAt"`
	}
	require.NoError(t, json.Unmarshal(data, &legacy))
	var geometry FixtureGeometry
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/fixtures/horizonte-equipamento-1/geometry", nil, &geometry))
	assert.Equal(t, legacy.RawUpdatedAt, geometry.Revision)
	assert.False(t, geometry.Configured)
	assert.Equal(t, Dimensions{Width: 1250, Height: 1650, Depth: 480}, geometry.Dimensions)
	require.Len(t, geometry.Modules, 1)
	assert.Len(t, geometry.Modules[0].Shelves, 5)

	var seeded FixtureGeometry
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/fixtures/horizonte-equipamento-2/geometry", nil, &seeded))
	assert.Equal(t, "horizonte-demo-geometry-1", seeded.Revision)
	assert.True(t, seeded.Configured)
	assert.Len(t, seeded.Modules[0].Shelves, 6)

	path := "/api/fixtures/horizonte-equipamento-1/geometry"
	write := func(revision string, modules any) map[string]any {
		return map[string]any{"revision": revision, "modules": modules}
	}
	opsExpectError(t, c, http.MethodPatch, path, write("outra", opsTestModules()), http.StatusConflict, "STALE_FIXTURE_GEOMETRY")
	status, data = c.do(http.MethodPatch, path, write(geometry.Revision, []map[string]any{{"id": "m1", "name": "M", "x": 0, "width": 600, "height": 1650, "depth": 480}}))
	require.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "INVALID_FIXTURE_GEOMETRY", errorCode(t, data))
	assert.Equal(t, "Revise os campos da geometria.", opsErrorMessage(t, data))
	overlap := opsTestModules()
	overlap[1].X = 590
	status, data = c.do(http.MethodPatch, path, write(geometry.Revision, overlap))
	require.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "INVALID_FIXTURE_GEOMETRY", errorCode(t, data))
	assert.Equal(t, "Módulo 2 se sobrepõe a outro módulo.", opsErrorMessage(t, data))

	modules := opsTestModules()
	modules[0].Name = "  Módulo de exposição "
	var saved FixtureGeometry
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, path, write(geometry.Revision, modules), &saved))
	assert.True(t, saved.Configured)
	assert.NotEqual(t, geometry.Revision, saved.Revision)
	require.Len(t, saved.Modules, 2)
	assert.Equal(t, "Módulo de exposição", saved.Modules[0].Name, "nomes gravados aparados")
	require.NotNil(t, saved.Modules[0].Shelves[1].CapacityKg)
	assert.Equal(t, 35.0, *saved.Modules[0].Shelves[1].CapacityKg)
	var reread FixtureGeometry
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, path, nil, &reread))
	assert.Equal(t, saved, reread)
	opsExpectError(t, c, http.MethodPatch, path, write(geometry.Revision, modules), http.StatusConflict, "STALE_FIXTURE_GEOMETRY")

	var fixture Fixture
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/fixtures/horizonte-equipamento-1", nil, &fixture))
	assert.Equal(t, 2, fixture.ShelfCount, "shelfCount passa a ser o total de prateleiras")
	assert.True(t, fixture.GeometryConfigured)

	// Reduzir as dimensões abaixo da geometria gravada é conflito.
	body := opsFixtureBody(fixture)
	body["dimensions"] = Dimensions{Width: 1200, Height: 1650, Depth: 480}
	status, data = c.do(http.MethodPatch, "/api/fixtures/horizonte-equipamento-1", body)
	require.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "FIXTURE_DIMENSIONS_CONFLICT", errorCode(t, data))
	assert.Equal(t, "Módulo 2 ultrapassa as dimensões do equipamento.", opsErrorMessage(t, data))
	body["dimensions"], body["shelfCount"] = Dimensions{Width: 1300, Height: 1700, Depth: 500}, 9
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/fixtures/horizonte-equipamento-1", body, &fixture))
	assert.Equal(t, 2, fixture.ShelfCount, "com geometria, shelfCount vem dos módulos")
	assert.True(t, fixture.GeometryConfigured)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, path, nil, &reread))
	assert.NotEqual(t, saved.Revision, reread.Revision, "editar o modelo troca a revisão da geometria")
	assert.Equal(t, saved.Modules, reread.Modules)

	// Modelo legado editado: revisão própria, ainda sem geometria configurada.
	var legacyFixture Fixture
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/fixtures/horizonte-equipamento-3", nil, &legacyFixture))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/fixtures/horizonte-equipamento-3", opsFixtureBody(legacyFixture), &legacyFixture))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/fixtures/horizonte-equipamento-3/geometry", nil, &reread))
	assert.False(t, reread.Configured)
	assert.NotEqual(t, opsJSONTime(legacyFixture.UpdatedAt), reread.Revision)

	// Cadastro.
	fields := map[string]any{
		"code": " EQ-TESTE ", "name": "Expositor modular", "type": "display",
		"dimensions": map[string]any{"width": 900, "height": 1800, "depth": 420}, "shelfCount": 4, "active": true,
	}
	status, data = c.do(http.MethodPost, "/api/fixtures", fields)
	require.Equal(t, http.StatusCreated, status, "%s", data)
	var created map[string]any
	require.NoError(t, json.Unmarshal(data, &created))
	assert.Equal(t, "EQ-TESTE", created["code"])
	assert.NotContains(t, created, "geometryConfigured")
	opsExpectError(t, c, http.MethodPost, "/api/fixtures", fields, http.StatusConflict, "DUPLICATE_FIXTURE_CODE")
	for name, change := range map[string]map[string]any{
		"prateleiras fracionadas": {"shelfCount": 2.5},
		"prateleiras demais":      {"shelfCount": 201},
		"tipo inválido":           {"type": "rack"},
		"sem dimensões":           {"dimensions": nil},
		"código vazio":            {"code": "  "},
	} {
		body := map[string]any{}
		for key, value := range fields {
			body[key] = value
		}
		body["code"] = "EQ-OUTRO"
		for key, value := range change {
			body[key] = value
		}
		status, data := c.do(http.MethodPost, "/api/fixtures", body)
		assert.Equal(t, http.StatusUnprocessableEntity, status, name)
		assert.Equal(t, "INVALID_FIXTURE", errorCode(t, data), name)
	}

	// Modelo novo: a revisão inicial é o updatedAt devolvido na criação.
	newPath := "/api/fixtures/" + created["id"].(string) + "/geometry"
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, newPath, nil, &geometry))
	assert.Equal(t, created["updatedAt"], geometry.Revision)
	single := []FixtureModule{{ID: "novo", Name: "Módulo 1", Width: 900, Height: 1800, Depth: 420, Shelves: []FixtureShelf{}}}
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, newPath, write(geometry.Revision, single), &saved))
	assert.True(t, saved.Configured)

	opsExpectError(t, c, http.MethodGet, "/api/fixtures/inexistente", nil, http.StatusNotFound, "FIXTURE_NOT_FOUND")
	opsExpectError(t, c, http.MethodGet, "/api/fixtures/aurora-equipamento-1/geometry", nil, http.StatusNotFound, "FIXTURE_NOT_FOUND")
	opsExpectError(t, c, http.MethodPatch, "/api/fixtures/inexistente/geometry", map[string]any{}, http.StatusNotFound, "FIXTURE_NOT_FOUND")
	opsExpectError(t, c, http.MethodPatch, "/api/fixtures/inexistente", opsFixtureBody(fixture), http.StatusNotFound, "FIXTURE_NOT_FOUND")

	lucas := ta.login(t, "lucas@demo.prateleira.test")
	require.Equal(t, http.StatusOK, lucas.doJSON(http.MethodGet, "/api/fixtures/aurora-equipamento-2/geometry", nil, &geometry))
	opsExpectError(t, lucas, http.MethodPatch, "/api/fixtures/aurora-equipamento-2/geometry", write(geometry.Revision, geometry.Modules),
		http.StatusForbidden, "FORBIDDEN")
}

func TestStoreFixtures_AlocacaoPosicaoRevisaoEModeloInativo(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	base := "/api/stores/horizonte-loja-1/fixtures"

	var page Page[StoreFixture]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, base, nil, &page))
	assert.EqualValues(t, 4, page.Total)
	first := page.Items[0]
	assert.Equal(t, "horizonte-loja-1-eq-1", first.AssignmentID)
	assert.Equal(t, "horizonte-equipamento-2", first.ID, "id é o do modelo")
	assert.Equal(t, "Corredor 1", first.Aisle)
	assert.Equal(t, "P-01", first.Position)
	assert.Equal(t, "Refrigerantes", first.Category)
	assert.Equal(t, 1, first.AssignmentRevision)
	assert.True(t, first.Active)
	assert.True(t, first.ModelActive)
	assert.True(t, first.GeometryConfigured)

	count := func(query string) int64 {
		t.Helper()
		var p Page[StoreFixture]
		require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, base+"?"+query, nil, &p), query)
		return p.Total
	}
	assert.EqualValues(t, 1, count("geometry=configured"))
	assert.EqualValues(t, 0, count("status=inactive"))
	assert.EqualValues(t, 1, count("search=corredor%203"))
	assert.EqualValues(t, 1, count("search=HIGIENE"), "a busca cobre a categoria da alocação")
	opsExpectError(t, c, http.MethodGet, base+"?storeId=horizonte-loja-2", nil, http.StatusNotFound, "STORE_NOT_FOUND")
	opsExpectError(t, c, http.MethodGet, "/api/stores/aurora-loja-1/fixtures", nil, http.StatusNotFound, "STORE_NOT_FOUND")

	fields := map[string]any{
		"fixtureId": "horizonte-equipamento-1", "aisle": " Corredor promocional ", "position": "P-92",
		"category": "", "active": true,
	}
	var created StoreFixture
	require.Equal(t, http.StatusCreated, c.doJSON(http.MethodPost, base, fields, &created))
	assert.Equal(t, "Corredor promocional", created.Aisle)
	assert.Equal(t, "horizonte-equipamento-1", created.ID)
	assert.Equal(t, 1, created.AssignmentRevision)
	assert.Equal(t, "Gôndola central", created.Name)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, base+"?pageSize=1", nil, &page))
	assert.Equal(t, created.AssignmentID, page.Items[0].AssignmentID, "alocação nova aparece no início")

	with := func(changes map[string]any) map[string]any {
		body := map[string]any{}
		for key, value := range fields {
			body[key] = value
		}
		for key, value := range changes {
			body[key] = value
		}
		return body
	}
	duplicate := with(map[string]any{"aisle": "CORREDOR 1", "position": "p-01"})
	opsExpectError(t, c, http.MethodPost, base, duplicate, http.StatusConflict, "DUPLICATE_FIXTURE_POSITION")
	duplicate["active"] = false
	status, _ := c.do(http.MethodPost, base, duplicate)
	assert.Equal(t, http.StatusCreated, status, "alocação inativa não ocupa a posição")
	opsExpectError(t, c, http.MethodPost, base, with(map[string]any{"fixtureId": "aurora-equipamento-1"}), http.StatusUnprocessableEntity, "FIXTURE_UNAVAILABLE")
	opsExpectError(t, c, http.MethodPost, base, with(map[string]any{"position": "P-94", "category": "Sem categoria"}), http.StatusUnprocessableEntity, "INVALID_FIXTURE_CATEGORY")
	opsExpectError(t, c, http.MethodPost, base, with(map[string]any{"aisle": " "}), http.StatusUnprocessableEntity, "INVALID_FIXTURE_ASSIGNMENT")
	opsExpectError(t, c, http.MethodPost, base+"?storeId=horizonte-loja-2", fields, http.StatusNotFound, "STORE_NOT_FOUND")

	path := base + "/" + created.AssignmentID
	update := with(map[string]any{"position": "P-93", "active": false})
	opsExpectError(t, c, http.MethodPatch, path, update, http.StatusUnprocessableEntity, "INVALID_FIXTURE_ASSIGNMENT")
	update["revision"] = 2
	opsExpectError(t, c, http.MethodPatch, path, update, http.StatusConflict, "STALE_FIXTURE_ASSIGNMENT")
	update["revision"] = 1
	var moved StoreFixture
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, path, update, &moved))
	assert.Equal(t, 2, moved.AssignmentRevision)
	assert.False(t, moved.Active)
	assert.False(t, moved.AssignmentActive)
	assert.True(t, moved.ModelActive)
	opsExpectError(t, c, http.MethodPatch, base+"/inexistente", update, http.StatusNotFound, "FIXTURE_ASSIGNMENT_NOT_FOUND")
	opsExpectError(t, c, http.MethodPatch, base+"/inexistente", map[string]any{}, http.StatusNotFound, "FIXTURE_ASSIGNMENT_NOT_FOUND")
	opsExpectError(t, c, http.MethodPatch, base+"/horizonte-loja-2-eq-1", update, http.StatusNotFound, "FIXTURE_ASSIGNMENT_NOT_FOUND")

	// Modelo inativo: continua na alocação ativa que já o usa, mas não serve
	// para alocação nova nem para reativar uma alocação.
	var kept StoreFixture
	require.Equal(t, http.StatusCreated, c.doJSON(http.MethodPost, base, with(map[string]any{"position": "P-95"}), &kept))
	var model Fixture
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/fixtures/horizonte-equipamento-1", nil, &model))
	model.Active = false
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/fixtures/horizonte-equipamento-1", opsFixtureBody(model), &model))

	opsExpectError(t, c, http.MethodPost, base, with(map[string]any{"position": "P-96"}), http.StatusUnprocessableEntity, "FIXTURE_UNAVAILABLE")
	update["revision"], update["active"] = 2, true
	opsExpectError(t, c, http.MethodPatch, path, update, http.StatusUnprocessableEntity, "FIXTURE_UNAVAILABLE")
	update["active"], update["aisle"] = false, "Corredor 9"
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, path, update, &moved))
	assert.Equal(t, 3, moved.AssignmentRevision)

	keep := with(map[string]any{"position": "P-95", "category": "Cafés", "revision": 1})
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, base+"/"+kept.AssignmentID, keep, &kept))
	assert.True(t, kept.AssignmentActive)
	assert.False(t, kept.ModelActive)
	assert.False(t, kept.Active, "active exige modelo e alocação ativos")
	assert.Equal(t, "Cafés", kept.Category)
	assert.EqualValues(t, 4, count("status=active"))
	assert.EqualValues(t, 3, count("status=inactive"))

	lucas := ta.login(t, "lucas@demo.prateleira.test")
	var aurora Page[StoreFixture]
	require.Equal(t, http.StatusOK, lucas.doJSON(http.MethodGet, "/api/stores/aurora-loja-1/fixtures", nil, &aurora))
	opsExpectError(t, lucas, http.MethodPost, "/api/stores/aurora-loja-1/fixtures", fields, http.StatusForbidden, "FORBIDDEN")
}

func TestStore_SortimentoExecucoesEIndicadores(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	store := "/api/stores/horizonte-loja-1"

	var assortment Page[AssortmentItem]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, store+"/assortment?pageSize=100", nil, &assortment))
	assert.EqualValues(t, 63, assortment.Total)
	first := assortment.Items[0]
	assert.Equal(t, "horizonte-produto-102", first.ProductID, "ordem de cadastro do sortimento")
	assert.Equal(t, "010002", first.SKU)
	assert.False(t, first.Active, "o primeiro item da loja nasce inativo")
	totals := func(path string) int64 {
		t.Helper()
		var page Page[json.RawMessage]
		require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, path, nil, &page), path)
		return page.Total
	}
	assert.EqualValues(t, 56, totals(store+"/assortment?status=active"))
	assert.EqualValues(t, 6, totals(store+"/assortment?category=Caf%C3%A9s"))
	assert.EqualValues(t, 5, totals(store+"/assortment?search=COLA"))

	var executions Page[StoreExecution]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, store+"/executions?pageSize=100", nil, &executions))
	require.NotEmpty(t, executions.Items)
	execution := executions.Items[0]
	assert.Equal(t, "horizonte-pub-1-horizonte-loja-1", execution.ID)
	assert.Equal(t, "horizonte-pub-1", execution.PublicationID)
	assert.Equal(t, "horizonte-pl-1", execution.PlanogramID)
	assert.Equal(t, "pending", execution.Status, "a cada três execuções, uma não começou")
	assert.Zero(t, execution.ExecutionRate)
	assert.Nil(t, execution.CompletedAt)
	var publications Page[Publication]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/publications?storeId=horizonte-loja-1&pageSize=100", nil, &publications))
	require.Len(t, executions.Items, len(publications.Items))
	for i, publication := range publications.Items {
		assert.Equal(t, publication.ID, executions.Items[i].PublicationID, "execuções na ordem das publicações")
	}
	done := totals(store + "/executions?status=done")
	assert.NotZero(t, done)
	assert.EqualValues(t, 0, totals(store+"/executions?status=outro"))
	var searched Page[StoreExecution]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, store+"/executions?pageSize=100&search=REFRIGERANTES", nil, &searched))
	require.NotEmpty(t, searched.Items)
	assert.Less(t, searched.Total, executions.Total)
	for _, item := range searched.Items {
		assert.Contains(t, normalize(item.Planogram), "refrigerantes", "busca pelo nome do planograma")
	}

	var indicators StoreIndicators
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, store+"/indicators", nil, &indicators))
	assert.EqualValues(t, 56, indicators.ActiveSkus)
	assert.EqualValues(t, 4, indicators.Fixtures)
	assert.Equal(t, totals("/api/planograms?storeId=horizonte-loja-1"), indicators.LinkedPlanograms)
	assert.Equal(t, publications.Total, indicators.Publications)
	assert.Equal(t, done, indicators.CompletedExecutions)
	assert.EqualValues(t, executions.Total, indicators.PendingExecutions+indicators.CompletedExecutions)
	require.NotNil(t, indicators.ExecutionRate)
	assert.InDelta(t, float64(done)/float64(executions.Total)*100, *indicators.ExecutionRate, 1e-9)

	// Loja sem execuções: executionRate null.
	require.NoError(t, ta.DB().Exec("DELETE FROM executions WHERE store_id = 'horizonte-loja-2'").Error)
	status, data := c.do(http.MethodGet, "/api/stores/horizonte-loja-2/indicators", nil)
	require.Equal(t, http.StatusOK, status)
	var rawIndicators map[string]any
	require.NoError(t, json.Unmarshal(data, &rawIndicators))
	assert.Contains(t, rawIndicators, "executionRate")
	assert.Nil(t, rawIndicators["executionRate"])

	opsExpectError(t, c, http.MethodGet, store+"/indicators?storeId=horizonte-loja-2", nil, http.StatusNotFound, "STORE_NOT_FOUND")
	opsExpectError(t, c, http.MethodGet, "/api/stores/aurora-loja-1/assortment", nil, http.StatusNotFound, "STORE_NOT_FOUND")

	approver := ta.login(t, "aprovador@demo.prateleira.test")
	for _, path := range []string{store + "/assortment", store + "/executions", store + "/indicators", store + "/fixtures"} {
		opsExpectError(t, approver, http.MethodGet, path, nil, http.StatusForbidden, "FORBIDDEN")
	}
}
