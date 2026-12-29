//go:build integration

package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// PNG 1x1, o mesmo dos testes do frontend (src/tests/catalog-library.test.ts).
var testPNG, _ = base64.StdEncoding.DecodeString(
	"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGPQSnP5DwADZgHU8mu8OwAAAABJRU5ErkJggg==")

var (
	testJPEG = []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}
	testWebP = []byte("RIFF\x1a\x00\x00\x00WEBPVP8 \x0e\x00\x00\x00")
)

type formPart struct {
	field    string
	fileName string // vazio: campo de texto
	content  []byte
}

// multipart envia um formulário multipart/form-data.
func (c *client) multipart(path string, parts ...formPart) (int, []byte) {
	c.t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for _, part := range parts {
		var dst io.Writer
		var err error
		if part.fileName != "" {
			dst, err = writer.CreateFormFile(part.field, part.fileName)
		} else {
			dst, err = writer.CreateFormField(part.field)
		}
		require.NoError(c.t, err)
		_, err = dst.Write(part.content)
		require.NoError(c.t, err)
	}
	require.NoError(c.t, writer.Close())
	req, err := http.NewRequestWithContext(c.t.Context(), http.MethodPost, c.base+path, &buf)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if c.company != "" {
		req.Header.Set("X-Company-Id", c.company)
	}
	return c.send(req)
}

func (c *client) uploadImage(name, altText, fileName string, content []byte) (int, []byte) {
	c.t.Helper()
	return c.multipart("/api/images",
		formPart{field: "file", fileName: fileName, content: content},
		formPart{field: "name", content: []byte(name)},
		formPart{field: "altText", content: []byte(altText)})
}

func (c *client) mustUpload(name, fileName string, content []byte) CatalogImage {
	c.t.Helper()
	status, body := c.uploadImage(name, "Frente da embalagem", fileName, content)
	require.Equal(c.t, http.StatusCreated, status, "%s", body)
	var image CatalogImage
	require.NoError(c.t, json.Unmarshal(body, &image))
	return image
}

func (c *client) link(productID, position string, imageID any) (int, []byte) {
	c.t.Helper()
	return c.do(http.MethodPatch, "/api/products/"+productID+"/images/"+position, map[string]any{"imageId": imageID})
}

// contentResponse é o que os testes conferem do download: status e cabeçalhos
// (o corpo já foi lido e fechado).
type contentResponse struct {
	StatusCode int
	Header     http.Header
}

// content baixa o binário e devolve status, cabeçalhos e conteúdo.
func (c *client) content(id string) (contentResponse, []byte) {
	c.t.Helper()
	req, err := http.NewRequestWithContext(c.t.Context(), http.MethodGet, c.base+"/api/images/"+id+"/content?variant=thumbnail", nil)
	require.NoError(c.t, err)
	req.Header.Set("X-Company-Id", c.company)
	resp, err := c.http.Do(req)
	require.NoError(c.t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(c.t, err)
	return contentResponse{StatusCode: resp.StatusCode, Header: resp.Header}, data
}

func (ta *testAPI) count(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	require.NoError(t, ta.db.Raw(sql, args...).Scan(&n).Error)
	return n
}

// storedFiles lista os arquivos gravados no diretório de uploads do teste.
func (ta *testAPI) storedFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	require.NoError(t, filepath.WalkDir(ta.files.Root(), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return err
	}))
	return files
}

func TestCategorias_ListaFiltraEOrdenaPeloNome(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	var page Page[Category]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/categories?pageSize=100", nil, &page))
	assert.EqualValues(t, 9, page.Total)
	names := make([]string, len(page.Items))
	for i, item := range page.Items {
		names[i] = item.Name
	}
	assert.Equal(t, []string{
		"Biscoitos", "Cafés", "Cervejas", "Congelados", "Higiene pessoal",
		"Laticínios", "Limpeza", "Mercearia", "Refrigerantes",
	}, names, "ordem de localeCompare em pt-BR")
	refrigerantes := page.Items[8]
	assert.Equal(t, "horizonte-categoria-1", refrigerantes.ID)
	assert.EqualValues(t, 12, refrigerantes.ProductCount)
	assert.True(t, refrigerantes.Active)
	assert.EqualValues(t, 9, page.Items[1].ProductCount)

	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/categories?search=%20CAFE%20", nil, &page))
	require.EqualValues(t, 1, page.Total, "busca sem acento e sem caixa")
	assert.Equal(t, "Cafés", page.Items[0].Name)

	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/categories?pageSize=2&page=2", nil, &page))
	assert.EqualValues(t, 9, page.Total)
	assert.Equal(t, []string{"Cervejas", "Congelados"}, []string{page.Items[0].Name, page.Items[1].Name})

	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/categories?status=inactive", nil, &page))
	assert.EqualValues(t, 0, page.Total)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/categories?status=qualquer", nil, &page))
	assert.EqualValues(t, 0, page.Total, "situação desconhecida não encontra nada, como no mock")

	var category Category
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/categories/horizonte-categoria-2", nil, &category))
	assert.Equal(t, "Cafés", category.Name)
	assert.EqualValues(t, 9, category.ProductCount)

	status, body := c.do(http.MethodGet, "/api/categories/aurora-categoria-1", nil)
	assert.Equal(t, http.StatusNotFound, status, "categoria de outra empresa")
	assert.Equal(t, "CATEGORY_NOT_FOUND", errorCode(t, body))

	// Planogramador não tem CATEGORY_VIEW.
	planner := ta.login(t, "planogramador@demo.prateleira.test")
	status, _ = planner.do(http.MethodGet, "/api/categories", nil)
	assert.Equal(t, http.StatusForbidden, status)
}

func TestCategorias_CriaValidaEEvitaNomeDuplicado(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	fields := map[string]any{"name": "  Bebidas artesanais ", "description": " Linha artesanal ", "active": true}
	var created Category
	require.Equal(t, http.StatusCreated, c.doJSON(http.MethodPost, "/api/categories", fields, &created))
	assert.Equal(t, "Bebidas artesanais", created.Name, "textos chegam aparados")
	assert.Equal(t, "Linha artesanal", created.Description)
	assert.EqualValues(t, 0, created.ProductCount)
	assert.NotEmpty(t, created.ID)
	assert.False(t, created.UpdatedAt.IsZero())

	var page Page[Category]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/categories?search=artesanais", nil, &page))
	require.Len(t, page.Items, 1)
	assert.Equal(t, created, page.Items[0], "a lista devolve o mesmo registro da criação")

	var workspace struct {
		Categories       []string `json:"categories"`
		ActiveCategories []string `json:"activeCategories"`
	}
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/workspace", nil, &workspace))
	assert.Contains(t, workspace.ActiveCategories, "Bebidas artesanais")
	assert.Equal(t, "Bebidas artesanais", workspace.Categories[0], "categoria nova no início, como o unshift do mock")

	for _, name := range []string{"  BEBIDAS ARTESANAIS ", "Bébidas Artesanais", "cafes"} {
		status, body := c.do(http.MethodPost, "/api/categories", map[string]any{"name": name, "description": "", "active": true})
		assert.Equal(t, http.StatusConflict, status, name)
		assert.Equal(t, "DUPLICATE_CATEGORY_NAME", errorCode(t, body), name)
	}
	status, body := c.do(http.MethodPatch, "/api/categories/horizonte-categoria-2", map[string]any{"name": "Bebidas artesanais", "description": "", "active": true})
	assert.Equal(t, http.StatusConflict, status, "renomear para o nome de outra categoria")
	assert.Equal(t, "DUPLICATE_CATEGORY_NAME", errorCode(t, body))

	invalid := []any{
		map[string]any{"name": "   ", "description": "", "active": true},
		map[string]any{"name": "Nova", "description": "", "active": "sim"},
		map[string]any{"name": "Nova", "active": true},
		map[string]any{"name": strings.Repeat("a", 121), "description": "", "active": true},
		map[string]any{"name": strings.Repeat("😀", 121), "description": "", "active": true},
		map[string]any{"name": "Nova", "description": strings.Repeat("d", 501), "active": true},
		map[string]any{"name": "Com\u0000nulo", "description": "", "active": true},
		[]byte(`{"name":`),
		[]byte(`null`),
	}
	for _, fields := range invalid {
		status, body := c.do(http.MethodPost, "/api/categories", fields)
		assert.Equal(t, http.StatusUnprocessableEntity, status, "%v", fields)
		assert.Equal(t, "INVALID_CATEGORY", errorCode(t, body), "%v", fields)
	}
	require.Equal(t, http.StatusCreated, c.doJSON(http.MethodPost, "/api/categories",
		map[string]any{"name": strings.Repeat("a", 120), "description": strings.Repeat("d", 500), "active": false}, &created))
	var stored Category
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/categories/"+created.ID, nil, &stored))
	assert.False(t, stored.Active, "categoria criada já inativa")
	assert.Equal(t, created, stored)

	// A validação vem antes da busca, como no mock.
	status, _ = c.do(http.MethodPatch, "/api/categories/inexistente", map[string]any{"name": ""})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	status, body = c.do(http.MethodPatch, "/api/categories/inexistente", map[string]any{"name": "Outra", "description": "", "active": true})
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "CATEGORY_NOT_FOUND", errorCode(t, body))

	// O índice único segura a corrida que a conferência prévia não vê.
	err := ta.db.Exec(`INSERT INTO categories (id, company_id, name, name_key) VALUES ('dup', 'horizonte', 'Cafés', 'cafes')`).Error
	assert.True(t, uniqueViolation(err, ""), "%v", err)
	assert.False(t, uniqueViolation(nil, ""))

	// Operador no Aurora consulta, mas não gerencia categorias.
	lucas := ta.login(t, "lucas@demo.prateleira.test")
	require.Equal(t, http.StatusOK, lucas.doJSON(http.MethodGet, "/api/categories", nil, &page))
	assert.EqualValues(t, 5, page.Total)
	status, _ = lucas.do(http.MethodPost, "/api/categories", map[string]any{"name": "Nova", "description": "", "active": true})
	assert.Equal(t, http.StatusForbidden, status)
	status, _ = lucas.do(http.MethodPatch, "/api/categories/aurora-categoria-1", map[string]any{"name": "Nova", "description": "", "active": true})
	assert.Equal(t, http.StatusForbidden, status)
}

func TestCategorias_RenomearAtualizaReferenciasEInativarPreservaVinculos(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	planograms := ta.count(t, "SELECT count(*) FROM planograms WHERE company_id = 'horizonte' AND category = 'Refrigerantes'")
	allocations := ta.count(t, "SELECT count(*) FROM store_fixtures WHERE company_id = 'horizonte' AND category = 'Refrigerantes'")
	require.NotZero(t, planograms)
	require.NotZero(t, allocations)
	auroraBeers := ta.count(t, "SELECT count(*) FROM products WHERE company_id = 'aurora' AND category = 'Cervejas'")
	require.NotZero(t, auroraBeers)

	var renamed Category
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/categories/horizonte-categoria-1",
		map[string]any{"name": "Bebidas com gás", "description": "", "active": true}, &renamed))
	assert.Equal(t, "horizonte-categoria-1", renamed.ID, "renomear mantém o ID")
	assert.Equal(t, "Bebidas com gás", renamed.Name)
	assert.EqualValues(t, 12, renamed.ProductCount)

	assert.Zero(t, ta.count(t, "SELECT count(*) FROM products WHERE company_id = 'horizonte' AND category = 'Refrigerantes'"))
	assert.EqualValues(t, 12, ta.count(t, "SELECT count(*) FROM products WHERE company_id = 'horizonte' AND category = 'Bebidas com gás'"))
	assert.EqualValues(t, 12, ta.count(t, "SELECT count(*) FROM products WHERE category = 'Bebidas com gás' AND updated_at = ?", renamed.UpdatedAt),
		"produtos renomeados ganham a data da edição")
	assert.Equal(t, planograms, ta.count(t, "SELECT count(*) FROM planograms WHERE company_id = 'horizonte' AND category = 'Bebidas com gás'"))
	assert.Equal(t, allocations, ta.count(t, "SELECT count(*) FROM store_fixtures WHERE category = 'Bebidas com gás' AND revision = 2"),
		"alocações renomeadas ganham nova revisão")
	assert.EqualValues(t, 1, ta.count(t, "SELECT count(*) FROM projects WHERE id = 'horizonte-projeto-1' AND category = 'Bebidas com gás' AND revision = 2"))

	var plans Page[Planogram]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/planograms?search=Bebidas%20com%20gas&pageSize=100", nil, &plans))
	assert.NotZero(t, plans.Total)

	// Mudar só a caixa é permitido (o nome normalizado é o da própria categoria).
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/categories/horizonte-categoria-1",
		map[string]any{"name": "bebidas com gás", "description": "Linha regular", "active": true}, &renamed))
	assert.EqualValues(t, 12, renamed.ProductCount)
	assert.Equal(t, "Linha regular", renamed.Description)

	// Renomear na Horizonte não mexe no Aurora, que também tem "Cervejas".
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/categories/horizonte-categoria-5",
		map[string]any{"name": "Cervejas especiais", "description": "", "active": true}, &renamed))
	assert.Equal(t, auroraBeers, ta.count(t, "SELECT count(*) FROM products WHERE company_id = 'aurora' AND category = 'Cervejas'"))

	// Inativar preserva os vínculos e tira a categoria dos novos vínculos.
	var inactive Category
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/categories/horizonte-categoria-1",
		map[string]any{"name": "bebidas com gás", "description": "", "active": false}, &inactive))
	assert.False(t, inactive.Active)
	assert.EqualValues(t, 12, inactive.ProductCount)
	var workspace struct {
		Categories       []string `json:"categories"`
		ActiveCategories []string `json:"activeCategories"`
	}
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/workspace", nil, &workspace))
	assert.Contains(t, workspace.Categories, "bebidas com gás")
	assert.NotContains(t, workspace.ActiveCategories, "bebidas com gás")
	var page Page[Category]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/categories?status=inactive", nil, &page))
	require.EqualValues(t, 1, page.Total)
	assert.Equal(t, "horizonte-categoria-1", page.Items[0].ID)

	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/categories/horizonte-categoria-1",
		map[string]any{"name": "bebidas com gás", "description": "", "active": true}, &inactive))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/workspace", nil, &workspace))
	assert.Contains(t, workspace.ActiveCategories, "bebidas com gás")
}

func TestImagens_EnviaServeEValidaOArquivo(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	status, body := c.uploadImage("  Embalagem de teste ", " Frente da embalagem ", "embalagem.png", testPNG)
	require.Equal(t, http.StatusCreated, status, "%s", body)
	var image CatalogImage
	require.NoError(t, json.Unmarshal(body, &image))
	assert.Equal(t, "Embalagem de teste", image.Name)
	assert.Equal(t, "Frente da embalagem", image.AltText)
	assert.Equal(t, "embalagem.png", image.FileName)
	assert.Equal(t, "image/png", image.MimeType)
	assert.EqualValues(t, len(testPNG), image.Size)
	assert.True(t, image.Active)
	assert.EqualValues(t, 0, image.ProductCount)
	assert.Equal(t, image.CreatedAt, image.UpdatedAt)

	// Registro: chave gerada pelo servidor, tamanho, tipo e sha256.
	var row catalogImageRow
	require.NoError(t, ta.db.Where("id = ?", image.ID).Take(&row).Error)
	assert.Equal(t, "horizonte", row.CompanyID)
	assert.Equal(t, "images/horizonte/"+image.ID, row.StorageKey)
	sum := sha256.Sum256(testPNG)
	assert.Equal(t, hex.EncodeToString(sum[:]), row.Checksum)
	stored, err := ta.files.Open(t.Context(), row.StorageKey)
	require.NoError(t, err)
	data, err := io.ReadAll(stored)
	require.NoError(t, err)
	require.NoError(t, stored.Close())
	assert.Equal(t, testPNG, data)

	resp, data := c.content(image.ID)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "image/png", resp.Header.Get("Content-Type"))
	assert.Equal(t, "private, no-store", resp.Header.Get("Cache-Control"))
	assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
	assert.Equal(t, testPNG, data)

	var detail CatalogImage
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images/"+image.ID, nil, &detail))
	assert.Equal(t, image, detail, "o detalhe devolve o mesmo registro do envio")

	jpeg := c.mustUpload("Foto", "FOTO.JPEG", testJPEG)
	assert.Equal(t, "image/jpeg", jpeg.MimeType)
	resp, data = c.content(jpeg.ID)
	assert.Equal(t, "image/jpeg", resp.Header.Get("Content-Type"))
	assert.Equal(t, testJPEG, data)
	webp := c.mustUpload("Lateral", "lateral.webp", testWebP)
	assert.Equal(t, "image/webp", webp.MimeType)

	// Tipo pela extensão e pela assinatura dos bytes.
	cases := []struct {
		name   string
		parts  []formPart
		status int
		code   string
	}{
		{"svg disfarçado", []formPart{{field: "file", fileName: "imagem.png", content: []byte("<svg></svg>")}, {field: "name", content: []byte("x")}, {field: "altText"}}, 415, "INVALID_IMAGE_CONTENT"},
		{"jpeg com extensão png", []formPart{{field: "file", fileName: "imagem.png", content: testJPEG}, {field: "name", content: []byte("x")}, {field: "altText"}}, 415, "INVALID_IMAGE_CONTENT"},
		{"extensão não suportada", []formPart{{field: "file", fileName: "imagem.gif", content: testPNG}, {field: "name", content: []byte("x")}, {field: "altText"}}, 415, "UNSUPPORTED_IMAGE"},
		{"sem arquivo", []formPart{{field: "name", content: []byte("x")}, {field: "altText"}}, 415, "UNSUPPORTED_IMAGE"},
		{"arquivo como texto", []formPart{{field: "file", content: testPNG}, {field: "name", content: []byte("x")}, {field: "altText"}}, 415, "UNSUPPORTED_IMAGE"},
		{"extensão antes dos campos", []formPart{{field: "file", fileName: "imagem.bmp", content: testPNG}}, 415, "UNSUPPORTED_IMAGE"},
		{"sem nome", []formPart{{field: "file", fileName: "a.png", content: testPNG}, {field: "altText"}}, 422, "INVALID_IMAGE_FIELDS"},
		{"nome em branco", []formPart{{field: "file", fileName: "a.png", content: testPNG}, {field: "name", content: []byte("  ")}, {field: "altText"}}, 422, "INVALID_IMAGE_FIELDS"},
		{"nome como arquivo", []formPart{{field: "file", fileName: "a.png", content: testPNG}, {field: "name", fileName: "nome.txt", content: []byte("x")}, {field: "altText"}}, 422, "INVALID_IMAGE_FIELDS"},
		{"nome longo", []formPart{{field: "file", fileName: "a.png", content: testPNG}, {field: "name", content: []byte(strings.Repeat("n", 121))}, {field: "altText"}}, 422, "INVALID_IMAGE_FIELDS"},
		{"texto alternativo longo", []formPart{{field: "file", fileName: "a.png", content: testPNG}, {field: "name", content: []byte("x")}, {field: "altText", content: []byte(strings.Repeat("t", 201))}}, 422, "INVALID_IMAGE_FIELDS"},
		{"campos antes da assinatura", []formPart{{field: "file", fileName: "a.png", content: []byte("texto")}, {field: "altText"}}, 422, "INVALID_IMAGE_FIELDS"},
	}
	for _, tc := range cases {
		status, body := c.multipart("/api/images", tc.parts...)
		assert.Equal(t, tc.status, status, "%s: %s", tc.name, body)
		assert.Equal(t, tc.code, errorCode(t, body), tc.name)
	}
	status, body = c.do(http.MethodPost, "/api/images", map[string]string{"name": "json"})
	assert.Equal(t, http.StatusUnsupportedMediaType, status, "corpo que não é multipart")
	assert.Equal(t, "UNSUPPORTED_IMAGE", errorCode(t, body))

	// Limite de 5 MiB: o arquivo no limite passa; um byte a mais é 413.
	atLimit := append(append([]byte{}, testPNG...), make([]byte, maxImageFileBytes-int64(len(testPNG)))...)
	status, body = c.uploadImage("No limite", "", "limite.png", atLimit)
	assert.Equal(t, http.StatusCreated, status, "%s", body)
	status, body = c.uploadImage("Grande", "", "grande.png", append(atLimit, 0))
	assert.Equal(t, http.StatusRequestEntityTooLarge, status)
	assert.Equal(t, "IMAGE_TOO_LARGE", errorCode(t, body))
	status, body = c.uploadImage("Grande", "", "grande.gif", append(atLimit, 0))
	assert.Equal(t, http.StatusUnsupportedMediaType, status, "extensão é conferida antes do tamanho")
	assert.Equal(t, "UNSUPPORTED_IMAGE", errorCode(t, body))

	// Só as imagens aceitas ficaram no disco.
	assert.Len(t, ta.storedFiles(t), 4)
}

func TestImagens_ApagaOArquivoQuandoOBancoFalha(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	drop := func() {
		ta.db.Exec("DROP TRIGGER IF EXISTS catalog_test_fail ON images")
		ta.db.Exec("DROP FUNCTION IF EXISTS catalog_test_fail()")
	}
	drop()
	t.Cleanup(drop)
	require.NoError(t, ta.db.Exec(`CREATE FUNCTION catalog_test_fail() RETURNS trigger AS $$
		BEGIN RAISE EXCEPTION 'falha simulada'; END $$ LANGUAGE plpgsql`).Error)
	require.NoError(t, ta.db.Exec(`CREATE TRIGGER catalog_test_fail BEFORE INSERT ON images
		FOR EACH ROW EXECUTE FUNCTION catalog_test_fail()`).Error)

	status, body := c.uploadImage("Embalagem", "", "embalagem.png", testPNG)
	assert.Equal(t, http.StatusInternalServerError, status, "%s", body)
	assert.Empty(t, ta.storedFiles(t), "o arquivo sem registro é apagado")
	assert.Zero(t, ta.count(t, "SELECT count(*) FROM images"))
}

func TestImagens_ListaEditaEArquiva(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	first := c.mustUpload("Café torrado", "cafe-frente.png", testPNG)
	second := c.mustUpload("Refrigerante", "cola.jpg", testJPEG)
	third := c.mustUpload("Biscoito", "biscoito.webp", testWebP)

	ids := func(page Page[CatalogImage]) []string {
		out := make([]string, len(page.Items))
		for i, item := range page.Items {
			out[i] = item.ID
		}
		return out
	}
	var page Page[CatalogImage]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images", nil, &page))
	assert.Equal(t, []string{third.ID, second.ID, first.ID}, ids(page), "novas primeiro")
	assert.Equal(t, 10, page.PageSize)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images?pageSize=2&page=2", nil, &page))
	assert.EqualValues(t, 3, page.Total)
	assert.Equal(t, []string{first.ID}, ids(page))

	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images?search=CAFE", nil, &page))
	assert.Equal(t, []string{first.ID}, ids(page), "busca pelo nome, sem acento")
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images?search=cola.jpg", nil, &page))
	assert.Equal(t, []string{second.ID}, ids(page), "busca pelo arquivo")
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images?search=frente%20da%20embalagem", nil, &page))
	assert.EqualValues(t, 3, page.Total, "busca pelo texto alternativo")

	// Edição de metadados e arquivamento.
	var updated CatalogImage
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPatch, "/api/images/"+second.ID,
		map[string]any{"name": " Cola lata ", "altText": "Lata de cola", "active": false}, &updated))
	assert.Equal(t, "Cola lata", updated.Name)
	assert.Equal(t, "Lata de cola", updated.AltText)
	assert.False(t, updated.Active)
	assert.Equal(t, second.CreatedAt, updated.CreatedAt)
	assert.Equal(t, second.FileName, updated.FileName)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images?status=inactive", nil, &page))
	assert.Equal(t, []string{second.ID}, ids(page))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images?status=active", nil, &page))
	assert.Equal(t, []string{third.ID, first.ID}, ids(page))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images?status=outro", nil, &page))
	assert.EqualValues(t, 0, page.Total)
	resp, _ := c.content(second.ID)
	assert.Equal(t, http.StatusOK, resp.StatusCode, "imagem arquivada continua servindo")

	for _, fields := range []any{
		map[string]any{"name": "", "altText": "", "active": true},
		map[string]any{"name": "Nome", "altText": strings.Repeat("t", 201), "active": true},
		map[string]any{"name": "Nome", "altText": ""},
		[]byte(`[]`),
	} {
		status, body := c.do(http.MethodPatch, "/api/images/"+first.ID, fields)
		assert.Equal(t, http.StatusUnprocessableEntity, status, "%v", fields)
		assert.Equal(t, "INVALID_IMAGE_FIELDS", errorCode(t, body))
	}
	status, body := c.do(http.MethodPatch, "/api/images/inexistente", map[string]any{"name": "Nome", "altText": "", "active": true})
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "IMAGE_NOT_FOUND", errorCode(t, body))
	for _, path := range []string{"/api/images/inexistente", "/api/images/inexistente/content", "/api/images/inexistente/products"} {
		status, body = c.do(http.MethodGet, path, nil)
		assert.Equal(t, http.StatusNotFound, status, path)
		assert.Equal(t, "IMAGE_NOT_FOUND", errorCode(t, body), path)
	}

	// Vínculo: com e sem uso.
	status, body = c.link("horizonte-produto-101", "front", first.ID)
	require.Equal(t, http.StatusOK, status, "%s", body)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images?usage=linked", nil, &page))
	assert.Equal(t, []string{first.ID}, ids(page))
	assert.EqualValues(t, 1, page.Items[0].ProductCount)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images?usage=unused", nil, &page))
	assert.Equal(t, []string{third.ID, second.ID}, ids(page))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images?usage=outro", nil, &page))
	assert.EqualValues(t, 0, page.Total)
}

func TestImagens_VinculosPorPosicaoEUsoPorProduto(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	const product = "horizonte-produto-101"

	image := c.mustUpload("Embalagem de teste", "embalagem.png", testPNG)
	replacement := c.mustUpload("Outra embalagem", "outra.png", testPNG)

	var assets []ProductImage
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/products/"+product+"/images", nil, &assets))
	assert.Empty(t, assets)
	assert.NotNil(t, assets, "lista vazia, não null")

	status, body := c.link(product, "front", image.ID)
	require.Equal(t, http.StatusOK, status, "%s", body)
	status, body = c.link(product, "side", image.ID)
	require.Equal(t, http.StatusOK, status, "%s", body)
	require.NoError(t, json.Unmarshal(body, &assets))
	require.Len(t, assets, 2)
	assert.Equal(t, "front", assets[0].Position)
	assert.Equal(t, "side", assets[1].Position)
	assert.Equal(t, image.ID, assets[1].Image.ID)
	assert.EqualValues(t, 1, assets[1].Image.ProductCount)

	var usages Page[ImageUsage]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images/"+image.ID+"/products", nil, &usages))
	assert.Equal(t, []ImageUsage{{ProductID: product, SKU: "010001", ProductName: "Cola original 350 ml", Positions: []string{"front", "side"}}}, usages.Items)
	var detail CatalogImage
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images/"+image.ID, nil, &detail))
	assert.EqualValues(t, 1, detail.ProductCount)
	assert.Equal(t, image.ID, ta.frontImage(t, product))

	// Remover a frontal mantém a lateral.
	status, _ = c.link(product, "front", nil)
	require.Equal(t, http.StatusOK, status)
	assert.Empty(t, ta.frontImage(t, product))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images/"+image.ID+"/products", nil, &usages))
	assert.Equal(t, []string{"side"}, usages.Items[0].Positions)

	// As posições saem na ordem em que foram vinculadas; substituir leva ao fim.
	require.Equal(t, http.StatusOK, statusOf(c.link(product, "top", image.ID)))
	require.Equal(t, http.StatusOK, statusOf(c.link(product, "side", replacement.ID)))
	require.Equal(t, http.StatusOK, statusOf(c.link(product, "side", image.ID)))
	require.Equal(t, http.StatusOK, statusOf(c.link(product, "front", image.ID)))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images/"+image.ID+"/products", nil, &usages))
	assert.Equal(t, []string{"front", "top", "side"}, usages.Items[0].Positions)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/products/"+product+"/images", nil, &assets))
	positions := make([]string, len(assets))
	for i, asset := range assets {
		positions[i] = asset.Position
	}
	assert.Equal(t, []string{"front", "side", "top"}, positions, "ProductImage[] segue a ordem do contrato")

	// Vários produtos: ordem por SKU, busca e paginação.
	require.Equal(t, http.StatusOK, statusOf(c.link("horizonte-produto-103", "back", image.ID)))
	require.Equal(t, http.StatusOK, statusOf(c.link("horizonte-produto-102", "front", image.ID)))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images/"+image.ID+"/products", nil, &usages))
	require.EqualValues(t, 3, usages.Total)
	assert.Equal(t, []string{"010001", "010002", "010003"}, []string{usages.Items[0].SKU, usages.Items[1].SKU, usages.Items[2].SKU})
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images/"+image.ID+"/products?search=1,5%20l", nil, &usages))
	require.EqualValues(t, 1, usages.Total)
	assert.Equal(t, "horizonte-produto-102", usages.Items[0].ProductID)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images/"+image.ID+"/products?search=010003", nil, &usages))
	assert.Equal(t, []string{"back"}, usages.Items[0].Positions)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images/"+image.ID+"/products?pageSize=2&page=2", nil, &usages))
	assert.EqualValues(t, 3, usages.Total)
	assert.Len(t, usages.Items, 1)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images/"+image.ID, nil, &detail))
	assert.EqualValues(t, 3, detail.ProductCount)

	// Substituir a frontal libera a imagem anterior.
	require.Equal(t, http.StatusOK, statusOf(c.link("horizonte-produto-102", "front", replacement.ID)))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images/"+replacement.ID, nil, &detail))
	assert.EqualValues(t, 1, detail.ProductCount)

	// Arquivada: continua no vínculo existente, mas não entra em vínculo novo.
	require.Equal(t, http.StatusOK, statusOf(c.do(http.MethodPatch, "/api/images/"+replacement.ID,
		map[string]any{"name": "Outra embalagem", "altText": "", "active": false})))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/products/horizonte-produto-102/images", nil, &assets))
	require.Len(t, assets, 1)
	assert.Equal(t, replacement.ID, assets[0].Image.ID)
	assert.False(t, assets[0].Image.Active)
	status, body = c.link("horizonte-produto-102", "top", replacement.ID)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "IMAGE_UNAVAILABLE", errorCode(t, body))
	status, _ = c.link("horizonte-produto-102", "front", replacement.ID)
	assert.Equal(t, http.StatusOK, status, "repetir o vínculo atual não exige imagem ativa")
	status, _ = c.link("horizonte-produto-102", "back", nil)
	assert.Equal(t, http.StatusOK, status, "remover posição vazia não muda nada")

	// Erros do corpo, da posição, do produto e da imagem.
	for _, tc := range []struct {
		position string
		body     any
	}{
		{"lado", map[string]any{"imageId": image.ID}},
		{"FRONT", map[string]any{"imageId": image.ID}},
		{"front", map[string]any{}},
		{"front", map[string]any{"imageId": ""}},
		{"front", map[string]any{"imageId": 10}},
		{"front", []byte(`{`)},
	} {
		status, body := c.do(http.MethodPatch, "/api/products/"+product+"/images/"+tc.position, tc.body)
		assert.Equal(t, http.StatusUnprocessableEntity, status, "%s %v", tc.position, tc.body)
		assert.Equal(t, "INVALID_IMAGE_LINK", errorCode(t, body))
	}
	status, body = c.link("inexistente", "front", image.ID)
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "PRODUCT_NOT_FOUND", errorCode(t, body))
	status, body = c.do(http.MethodGet, "/api/products/inexistente/images", nil)
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "PRODUCT_NOT_FOUND", errorCode(t, body))
	status, body = c.link(product, "top", "inexistente")
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "IMAGE_UNAVAILABLE", errorCode(t, body))
}

func TestImagens_IsolamentoPorEmpresaEPermissoes(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	image := c.mustUpload("Embalagem", "embalagem.png", testPNG)
	require.Equal(t, http.StatusOK, statusOf(c.link("horizonte-produto-101", "front", image.ID)))

	// Mariana troca para o Aurora, onde é operadora.
	require.Equal(t, http.StatusOK, statusOf(c.do(http.MethodPost, "/api/auth/company", map[string]string{"companyId": "aurora"})))
	status, _ := c.do(http.MethodGet, "/api/images/"+image.ID+"/content", nil)
	assert.Equal(t, http.StatusForbidden, status, "cabeçalho da empresa que deixou de ser a ativa")

	c.company = "aurora"
	for _, path := range []string{"/api/images/" + image.ID, "/api/images/" + image.ID + "/content", "/api/images/" + image.ID + "/products"} {
		status, body := c.do(http.MethodGet, path, nil)
		assert.Equal(t, http.StatusNotFound, status, path)
		assert.Equal(t, "IMAGE_NOT_FOUND", errorCode(t, body), path)
	}
	var page Page[CatalogImage]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/images", nil, &page))
	assert.EqualValues(t, 0, page.Total)
	status, body := c.do(http.MethodGet, "/api/products/horizonte-produto-101/images", nil)
	assert.Equal(t, http.StatusNotFound, status, "produto de outra empresa")
	assert.Equal(t, "PRODUCT_NOT_FOUND", errorCode(t, body))

	// Operadora: consulta, mas não envia, não edita e não vincula.
	status, _ = c.uploadImage("Embalagem", "", "embalagem.png", testPNG)
	assert.Equal(t, http.StatusForbidden, status)
	status, _ = c.do(http.MethodPatch, "/api/images/"+image.ID, map[string]any{"name": "x", "altText": "", "active": true})
	assert.Equal(t, http.StatusForbidden, status)
	status, _ = c.link("aurora-produto-101", "front", image.ID)
	assert.Equal(t, http.StatusForbidden, status)

	// Planogramador vincula (PRODUCT_EDIT + IMAGE_VIEW), mas não envia.
	planner := ta.login(t, "planogramador@demo.prateleira.test")
	status, _ = planner.uploadImage("Embalagem", "", "embalagem.png", testPNG)
	assert.Equal(t, http.StatusForbidden, status)
	status, body = planner.link("horizonte-produto-102", "front", image.ID)
	assert.Equal(t, http.StatusOK, status, "%s", body)
	resp, _ := planner.content(image.ID)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	// Aprovadora não tem IMAGE_VIEW.
	approver := ta.login(t, "aprovador@demo.prateleira.test")
	for _, path := range []string{"/api/images", "/api/images/" + image.ID + "/content", "/api/products/horizonte-produto-101/images"} {
		status, _ := approver.do(http.MethodGet, path, nil)
		assert.Equal(t, http.StatusForbidden, status, path)
	}

	// Imagem de outra empresa não entra em vínculo.
	aurora := ta.insertImage(t, "aurora")
	mariana := ta.login(t, "mariana@demo.prateleira.test")
	status, body = mariana.link("horizonte-produto-101", "side", aurora)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "IMAGE_UNAVAILABLE", errorCode(t, body))
}

// insertImage grava uma imagem direto no banco de outra empresa (ninguém da
// demonstração gerencia imagens no Aurora).
func (ta *testAPI) insertImage(t *testing.T, company string) string {
	t.Helper()
	id := newID()
	require.NoError(t, ta.db.Exec(`INSERT INTO images (id, company_id, name, file_name, mime_type, size, storage_key, checksum)
		VALUES (?, ?, 'Outra empresa', 'outra.png', 'image/png', 1, ?, ?)`,
		id, company, "images/"+company+"/"+id, strings.Repeat("0", 64)).Error)
	return id
}

func (ta *testAPI) frontImage(t *testing.T, productID string) string {
	t.Helper()
	var id *string
	require.NoError(t, ta.db.Raw("SELECT image_id FROM products WHERE id = ?", productID).Scan(&id).Error)
	if id == nil {
		return ""
	}
	return *id
}

func statusOf(status int, _ []byte) int { return status }

// uploadBySKU envia pela rota do lote: arquivo, nome, texto alternativo, SKU e,
// se informada, a posição.
func (c *client) uploadBySKU(sku, position, fileName string, content []byte) (int, []byte) {
	c.t.Helper()
	parts := []formPart{
		{field: "file", fileName: fileName, content: content},
		{field: "name", content: []byte(strings.TrimSuffix(fileName, filepath.Ext(fileName)))},
		{field: "altText", content: []byte("")},
		{field: "sku", content: []byte(sku)},
	}
	if position != "" {
		parts = append(parts, formPart{field: "position", content: []byte(position)})
	}
	return c.multipart("/api/images/by-sku", parts...)
}

func TestImagens_EnvioPeloSKUVinculaNaMesmaGravacao(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")

	// SKU do nome do arquivo, sem posição: entra como frontal.
	status, body := c.uploadBySKU("010001", "", "010001.png", testPNG)
	require.Equal(t, http.StatusCreated, status, "%s", body)
	var first ProductImageUpload
	require.NoError(t, json.Unmarshal(body, &first))
	assert.Equal(t, ProductImageTarget{ID: "horizonte-produto-101", SKU: "010001", Name: "Cola original 350 ml"}, first.Product)
	assert.Equal(t, "front", first.Position)
	assert.False(t, first.Replaced)
	assert.Equal(t, "010001", first.Image.Name)
	assert.EqualValues(t, 1, first.Image.ProductCount)
	assert.Equal(t, first.Image.ID, ta.frontImage(t, "horizonte-produto-101"))

	// De novo na mesma posição: substitui, e a anterior continua na biblioteca.
	status, body = c.uploadBySKU(" 010001 ", "front", "010001.jpg", testJPEG)
	require.Equal(t, http.StatusCreated, status, "%s", body)
	var second ProductImageUpload
	require.NoError(t, json.Unmarshal(body, &second))
	assert.True(t, second.Replaced)
	assert.Equal(t, second.Image.ID, ta.frontImage(t, "horizonte-produto-101"))
	assert.EqualValues(t, 1, ta.count(t, "SELECT count(*) FROM images WHERE id = ?", first.Image.ID))

	// GTIN quando nenhum SKU bate; outra posição vai para os vínculos extras.
	status, body = c.uploadBySKU("2000000001029", "side", "lateral.webp", testWebP)
	require.Equal(t, http.StatusCreated, status, "%s", body)
	var side ProductImageUpload
	require.NoError(t, json.Unmarshal(body, &side))
	assert.Equal(t, "horizonte-produto-102", side.Product.ID)
	assert.Equal(t, "side", side.Position)
	assert.EqualValues(t, 1, ta.count(t,
		"SELECT count(*) FROM product_image_links WHERE product_id = 'horizonte-produto-102' AND position = 'side' AND image_id = ?", side.Image.ID))
	assert.Empty(t, ta.frontImage(t, "horizonte-produto-102"))

	// Nada é gravado sem produto, sem SKU, com posição inválida ou conteúdo errado.
	files := len(ta.storedFiles(t))
	images := ta.count(t, "SELECT count(*) FROM images")
	for _, tc := range []struct {
		sku, position, fileName string
		content                 []byte
		status                  int
		code                    string
	}{
		{"999999", "", "999999.png", testPNG, http.StatusNotFound, "PRODUCT_NOT_FOUND"},
		{"aurora-só", "", "x.png", testPNG, http.StatusNotFound, "PRODUCT_NOT_FOUND"},
		{"   ", "", "vazio.png", testPNG, http.StatusUnprocessableEntity, "INVALID_IMAGE_LINK"},
		{"010001", "diagonal", "010001.png", testPNG, http.StatusUnprocessableEntity, "INVALID_IMAGE_LINK"},
		{"010001", "", "010001.png", testJPEG, http.StatusUnsupportedMediaType, "INVALID_IMAGE_CONTENT"},
		{"010001", "", "010001.gif", testPNG, http.StatusUnsupportedMediaType, "UNSUPPORTED_IMAGE"},
	} {
		status, body := c.uploadBySKU(tc.sku, tc.position, tc.fileName, tc.content)
		assert.Equal(t, tc.status, status, "%s %s: %s", tc.sku, tc.fileName, body)
		assert.Equal(t, tc.code, errorCode(t, body), "%s %s", tc.sku, tc.fileName)
	}
	assert.Len(t, ta.storedFiles(t), files, "nenhum arquivo novo")
	assert.Equal(t, images, ta.count(t, "SELECT count(*) FROM images"), "nenhum registro novo")

	// O SKU é procurado só na empresa ativa.
	status, body = c.uploadBySKU("2000000051017", "", "aurora.png", testPNG)
	assert.Equal(t, http.StatusNotFound, status, "GTIN de produto do Aurora")
	assert.Equal(t, "PRODUCT_NOT_FOUND", errorCode(t, body))

	// Exige enviar imagem e editar produto: o planogramador só vincula, a
	// aprovadora nem consulta imagens.
	for _, email := range []string{"planogramador@demo.prateleira.test", "aprovador@demo.prateleira.test"} {
		status, _ := ta.login(t, email).uploadBySKU("010001", "", "010001.png", testPNG)
		assert.Equal(t, http.StatusForbidden, status, email)
	}
}
