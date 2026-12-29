//go:build integration

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// Importação de produtos por CSV contra o Postgres, do envio até o worker
// gravar no catálogo. Os cenários seguem src/tests/imports.test.ts.

const importHead = "SKU;NOME;CATEGORIA;MARCA;FORNECEDOR"

// uploadCSV envia o multipart como o frontend (src/services/api/imports.ts).
// fields sobrescreve type, delimiter, decimal e encoding; valor vazio omite o
// campo.
func (c *client) uploadCSV(fileName string, content []byte, fields map[string]string) (int, []byte) {
	c.t.Helper()
	values := map[string]string{"type": "products", "delimiter": ";", "decimal": ",", "encoding": "utf-8"}
	for key, value := range fields {
		values[key] = value
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if values["type"] != "" {
		require.NoError(c.t, writer.WriteField("type", values["type"]))
	}
	if fileName != "" {
		part, err := writer.CreateFormFile("file", fileName)
		require.NoError(c.t, err)
		_, err = part.Write(content)
		require.NoError(c.t, err)
	}
	for _, key := range []string{"delimiter", "decimal", "encoding"} {
		if values[key] != "" {
			require.NoError(c.t, writer.WriteField(key, values[key]))
		}
	}
	require.NoError(c.t, writer.Close())
	req, err := http.NewRequestWithContext(c.t.Context(), http.MethodPost, c.base+"/api/imports", &body)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-Company-Id", c.company)
	return c.send(req)
}

func (c *client) createImport(csv string) ImportJob {
	c.t.Helper()
	status, data := c.uploadCSV("catalogo.csv", []byte(csv), nil)
	require.Equal(c.t, http.StatusCreated, status, "%s", data)
	var job ImportJob
	require.NoError(c.t, json.Unmarshal(data, &job))
	return job
}

func (c *client) validateMapping(id string, mapping importMapping, createCategories bool) (int, ImportJob, []byte) {
	c.t.Helper()
	status, data := c.do(http.MethodPost, "/api/imports/"+id+"/validate", map[string]any{"mapping": mapping, "createCategories": createCategories})
	var job ImportJob
	if status == http.StatusOK {
		require.NoError(c.t, json.Unmarshal(data, &job))
	}
	return status, job, data
}

func (c *client) executeImport(id string, revision int) (int, ImportJob, []byte) {
	c.t.Helper()
	status, data := c.do(http.MethodPost, "/api/imports/"+id+"/execute", map[string]int{"revision": revision})
	var job ImportJob
	if status < 300 {
		require.NoError(c.t, json.Unmarshal(data, &job))
	}
	return status, job, data
}

// waitImport consulta o job até o worker encerrar o processamento.
func (c *client) waitImport(id string) ImportJob {
	c.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var job ImportJob
		require.Equal(c.t, http.StatusOK, c.doJSON(http.MethodGet, "/api/imports/"+id, nil, &job))
		if job.Status != "processing" {
			return job
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("importação %s continua em processamento", id)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func importProduct(t *testing.T, db *gorm.DB, companyID, sku string) *productRow {
	t.Helper()
	var rows []productRow
	require.NoError(t, db.Where("company_id = ? AND sku = ?", companyID, sku).Find(&rows).Error)
	if len(rows) == 0 {
		return nil
	}
	return &rows[0]
}

func TestImports_FluxoCompletoAteOWorkerGravar(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	db := ta.DB()

	csv := importHead + ";LARGURA_MM;ALTURA_MM;PROFUNDIDADE_MM\n" +
		"000091;Novo café;Cafés;Serra;Origem;72,5;130;45\n" +
		"010001;Produto revisado;Refrigerantes;Marca;Origem;81;120;40\n" +
		"000092;Produto inválido;Desconhecida;Serra;Origem;;;"
	status, data := c.uploadCSV("catalogo.csv", []byte(csv), nil)
	require.Equal(t, http.StatusCreated, status, "%s", data)
	assert.NotContains(t, string(data), "createCategories", "o campo só aparece depois da validação")
	var job ImportJob
	require.NoError(t, json.Unmarshal(data, &job))
	assert.Equal(t, "uploaded", job.Status)
	assert.Equal(t, "products", job.Type)
	assert.Equal(t, "Mariana Costa", job.CreatedBy)
	assert.Equal(t, 3, job.Total)
	assert.Equal(t, "000091", job.Sample[0].Cells[0])
	assert.Equal(t, importMapping{"sku": 0, "name": 1, "category": 2, "brand": 3, "supplier": 4, "width": 5, "height": 6, "depth": 7}, job.SuggestedMapping)
	assert.Nil(t, job.Mapping)
	assert.Nil(t, job.Validation)
	assert.Nil(t, job.FinishedAt)

	status, data = c.do(http.MethodGet, "/api/imports/"+job.ID+"/rows?revision=1", nil)
	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, "STALE_IMPORT_VALIDATION", errorCode(t, data))

	status, checked, data := c.validateMapping(job.ID, job.SuggestedMapping, false)
	require.Equal(t, http.StatusOK, status, "%s", data)
	assert.Equal(t, &importValidation{Revision: 1, Inserted: 1, Updated: 1, Invalid: 1}, checked.Validation)
	assert.Equal(t, "validated", checked.Status)
	require.NotNil(t, checked.CreateCategories)
	assert.False(t, *checked.CreateCategories)

	var rows Page[ImportRow]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/imports/"+job.ID+"/rows?revision=1&status=invalid&page=1&pageSize=10", nil, &rows))
	require.Len(t, rows.Items, 1)
	assert.Equal(t, "000092", rows.Items[0].SKU)
	assert.Equal(t, 4, rows.Items[0].Line)
	require.Len(t, rows.Items[0].Errors, 1)
	assert.Equal(t, "category", *rows.Items[0].Errors[0].Field)
	assert.Equal(t, "Categoria não encontrada na empresa.", rows.Items[0].Errors[0].Message)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/imports/"+job.ID+"/rows?revision=1&search=REVISADO", nil, &rows))
	require.Len(t, rows.Items, 1)
	assert.Equal(t, "update", rows.Items[0].Action)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/imports/"+job.ID+"/rows?revision=1&status=valid&pageSize=1&page=2", nil, &rows))
	assert.EqualValues(t, 2, rows.Total)
	assert.Equal(t, "010001", rows.Items[0].SKU)
	assert.Nil(t, importProduct(t, db, "horizonte", "000091"), "a validação não altera o catálogo")

	status, scheduled, _ := c.executeImport(job.ID, 1)
	require.Equal(t, http.StatusAccepted, status)
	assert.Equal(t, "processing", scheduled.Status)
	status, again, _ := c.executeImport(job.ID, 1)
	assert.Contains(t, []int{http.StatusAccepted, http.StatusOK}, status, "repetir a execução devolve o job")
	assert.Equal(t, job.ID, again.ID)

	done := c.waitImport(job.ID)
	assert.Equal(t, "completed_with_errors", done.Status)
	assert.Equal(t, &importResult{Inserted: 1, Updated: 1, Skipped: 1}, done.Result)
	require.NotNil(t, done.FinishedAt)
	assert.Nil(t, done.Failure)

	inserted := importProduct(t, db, "horizonte", "000091")
	require.NotNil(t, inserted)
	assert.Equal(t, "Cafés", inserted.Category)
	assert.Equal(t, "un", inserted.Unit)
	assert.True(t, inserted.Active)
	assert.Equal(t, &Dimensions{Width: 72.5, Height: 130, Depth: 45}, inserted.product().Dimensions)
	assert.Nil(t, inserted.EAN)
	var first string
	require.NoError(t, db.Raw("SELECT id FROM products WHERE company_id = 'horizonte' ORDER BY seq DESC LIMIT 1").Scan(&first).Error)
	assert.Equal(t, inserted.ID, first, "produto novo entra no início da lista, como no mock")

	updated := importProduct(t, db, "horizonte", "010001")
	require.NotNil(t, updated)
	assert.Equal(t, "horizonte-produto-101", updated.ID)
	assert.Equal(t, "Produto revisado", updated.Name)
	assert.Equal(t, "Marca", updated.Brand)
	require.NotNil(t, updated.EAN)
	assert.Equal(t, "2000000001012", *updated.EAN, "GTIN fora do mapeamento é preservado")
	assert.Equal(t, &Dimensions{Width: 81, Height: 120, Depth: 40}, updated.product().Dimensions)
	assert.Nil(t, importProduct(t, db, "horizonte", "000092"))

	status, repeated, _ := c.executeImport(job.ID, 1)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "completed_with_errors", repeated.Status)
	assert.Equal(t, done.Result, repeated.Result)

	var history Page[ImportSummary]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/imports?page=1&pageSize=10", nil, &history))
	require.NotEmpty(t, history.Items)
	assert.Equal(t, job.ID, history.Items[0].ID)
	assert.Equal(t, "completed_with_errors", history.Items[0].Status)
	assert.Equal(t, done.Result, history.Items[0].Result)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/imports?search=MARIANA&status=completed_with_errors", nil, &history))
	assert.EqualValues(t, 1, history.Total)
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/imports?status=failed", nil, &history))
	assert.EqualValues(t, 0, history.Total)

	status, data = c.do(http.MethodPost, "/api/imports/"+job.ID+"/validate", map[string]any{"mapping": job.SuggestedMapping})
	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, "IMPORT_NOT_EDITABLE", errorCode(t, data))

	// A central de consultas lê o mesmo catálogo.
	var found Page[QueryRow]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPost, "/api/queries/run", map[string]any{
		"source": "products", "columns": []string{"sku", "name", "width"}, "filters": map[string]string{"search": "NOVO CAFE"},
		"sort": map[string]string{"column": "sku", "direction": "asc"}, "page": 1, "pageSize": 10,
	}, &found))
	require.Len(t, found.Items, 1)
	assert.Equal(t, inserted.ID, found.Items[0].ProductID)
}

func TestImports_MapeamentoRevisaoESemLinhasValidas(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	job := c.createImport(importHead + "\n000099;Produto A;Cafés;Marca;Origem\n000099;Produto B;Cafés;Marca;Origem")

	duplicate := importMapping{}
	for field, index := range job.SuggestedMapping {
		duplicate[field] = index
	}
	duplicate["brand"] = job.SuggestedMapping["name"]
	status, _, data := c.validateMapping(job.ID, duplicate, false)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "INVALID_IMPORT_MAPPING", errorCode(t, data))
	assert.Contains(t, string(data), "Cada coluna pode ser mapeada para apenas um campo.")

	for body, message := range map[string]string{
		`{"mapping":{"sku":0,"name":1,"category":2,"brand":3}}`:                                      "Mapeie os campos obrigatórios: Fornecedor.",
		`{"mapping":{"sku":0,"name":1,"category":2,"brand":3,"supplier":4,"ean":9}}`:                 "Selecione apenas colunas existentes no arquivo.",
		`{"mapping":{"sku":0,"name":1,"category":2,"brand":3,"supplier":4,"width":0}}`:               "Cada coluna pode ser mapeada para apenas um campo.",
		`{"mapping":{"sku":0,"name":1,"category":2,"brand":3,"supplier":4,"preco":5}}`:               "Revise o mapeamento do arquivo.",
		`{"mapping":{"sku":0,"name":1,"category":2,"brand":3,"supplier":4},"createCategories":null}`: "Revise o mapeamento do arquivo.",
		`{"mapping":[0,1]}`: "Revise o mapeamento do arquivo.",
		`não é json`:        "Revise o mapeamento do arquivo.",
	} {
		status, data := c.do(http.MethodPost, "/api/imports/"+job.ID+"/validate", []byte(body))
		assert.Equal(t, http.StatusUnprocessableEntity, status, body)
		assert.Equal(t, "INVALID_IMPORT_MAPPING", errorCode(t, data), body)
		assert.Contains(t, string(data), message, body)
	}

	status, _, _ = c.validateMapping(job.ID, job.SuggestedMapping, false)
	require.Equal(t, http.StatusOK, status)
	status, second, _ := c.validateMapping(job.ID, job.SuggestedMapping, false)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, &importValidation{Revision: 2, Inserted: 0, Updated: 0, Invalid: 2}, second.Validation)

	status, data = c.do(http.MethodGet, "/api/imports/"+job.ID+"/rows?revision=1", nil)
	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, "STALE_IMPORT_VALIDATION", errorCode(t, data))
	status, _, data = c.executeImport(job.ID, 1)
	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, "STALE_IMPORT_VALIDATION", errorCode(t, data))
	status, data = c.do(http.MethodPost, "/api/imports/"+job.ID+"/execute", []byte(`{"revision":"2"}`))
	assert.Equal(t, http.StatusConflict, status, "revisão que não é número inteiro equivale a revisão desatualizada")
	assert.Equal(t, "STALE_IMPORT_VALIDATION", errorCode(t, data))
	status, _, data = c.executeImport(job.ID, 2)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "IMPORT_NO_VALID_ROWS", errorCode(t, data))

	var rows Page[ImportRow]
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/imports/"+job.ID+"/rows?revision=%202%20", nil, &rows))
	require.Len(t, rows.Items, 2)
	for _, row := range rows.Items {
		assert.Equal(t, "invalid", row.Action)
		require.NotEmpty(t, row.Errors)
		assert.Equal(t, "sku", *row.Errors[0].Field)
	}

	status, data = c.do(http.MethodGet, "/api/imports/nao-existe", nil)
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "IMPORT_NOT_FOUND", errorCode(t, data))
	status, data = c.do(http.MethodPost, "/api/imports/nao-existe/execute", map[string]int{"revision": 1})
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "IMPORT_NOT_FOUND", errorCode(t, data))
}

func TestImports_CatalogoAlteradoDepoisDaValidacao(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	db := ta.DB()
	job := c.createImport(importHead + "\n010001;Nome do CSV;Refrigerantes;Importada;Origem")
	status, checked, _ := c.validateMapping(job.ID, job.SuggestedMapping, false)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, 1, checked.Validation.Updated)

	// Edição em paralelo, como faria o cadastro de produtos.
	require.NoError(t, db.Exec("UPDATE products SET name = 'Edição em paralelo', updated_at = now() WHERE id = 'horizonte-produto-101'").Error)
	status, _, _ = c.executeImport(job.ID, 1)
	require.Equal(t, http.StatusAccepted, status)
	failed := c.waitImport(job.ID)
	assert.Equal(t, "failed", failed.Status)
	require.NotNil(t, failed.Failure)
	assert.Equal(t, "O catálogo mudou após a validação. Revise o mapeamento e valide o arquivo novamente.", *failed.Failure)
	assert.Nil(t, failed.Result)
	assert.NotNil(t, failed.FinishedAt)
	assert.Equal(t, "Edição em paralelo", importProduct(t, db, "horizonte", "010001").Name)

	status, _, data := c.executeImport(job.ID, 1)
	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, "IMPORT_NOT_READY", errorCode(t, data))

	status, revalidated, _ := c.validateMapping(job.ID, job.SuggestedMapping, false)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, &importValidation{Revision: 2, Inserted: 0, Updated: 1, Invalid: 0}, revalidated.Validation)
	assert.Nil(t, revalidated.Failure)
	assert.Nil(t, revalidated.FinishedAt)
	status, _, _ = c.executeImport(job.ID, 2)
	require.Equal(t, http.StatusAccepted, status)
	assert.Equal(t, "completed", c.waitImport(job.ID).Status)
	assert.Equal(t, "Nome do CSV", importProduct(t, db, "horizonte", "010001").Name)
}

func TestImports_ArquivoInvalidoLimitesEEscopo(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	valid := []byte(importHead + "\n1;Produto;Cafés;Marca;Origem")

	for name, upload := range map[string]func() (int, []byte){
		"extensão":    func() (int, []byte) { return c.uploadCSV("arquivo.xlsx", valid, nil) },
		"tipo":        func() (int, []byte) { return c.uploadCSV("catalogo.csv", valid, map[string]string{"type": "stores"}) },
		"sem tipo":    func() (int, []byte) { return c.uploadCSV("catalogo.csv", valid, map[string]string{"type": ""}) },
		"sem arquivo": func() (int, []byte) { return c.uploadCSV("", nil, nil) },
		"json": func() (int, []byte) {
			return c.do(http.MethodPost, "/api/imports", map[string]string{"type": "products"})
		},
		"nome muito longo": func() (int, []byte) { return c.uploadCSV(strings.Repeat("a", 252)+".csv", valid, nil) },
	} {
		status, data := upload()
		assert.Equal(t, http.StatusUnsupportedMediaType, status, name)
		assert.Equal(t, "UNSUPPORTED_IMPORT_FILE", errorCode(t, data), name)
	}

	status, data := c.uploadCSV("CATALOGO.CSV", []byte(importHead+"\n1;\"Produto"), nil)
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "INVALID_CSV", errorCode(t, data))
	assert.Contains(t, string(data), "Campo entre aspas sem fechamento na linha 2.")
	status, data = c.uploadCSV("catalogo.csv", valid, map[string]string{"delimiter": "|"})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "INVALID_CSV_OPTIONS", errorCode(t, data))
	status, data = c.uploadCSV("catalogo.csv", valid, map[string]string{"encoding": ""})
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, "INVALID_CSV_OPTIONS", errorCode(t, data))

	// 5 MiB é o limite do arquivo; acima do limite do corpo a leitura para antes.
	for _, size := range []int{csvUploadLimit + 1, importMaxBody + 1} {
		status, data = c.uploadCSV("grande.csv", bytes.Repeat([]byte("a"), size), nil)
		assert.Equal(t, http.StatusRequestEntityTooLarge, status, "%d bytes", size)
		assert.Equal(t, "IMPORT_FILE_TOO_LARGE", errorCode(t, data))
	}
	line := []byte("1;" + strings.Repeat("x", 1000) + ";Cafés;Marca;Origem\n")
	big := append([]byte(importHead+"\n"), bytes.Repeat(line, (csvUploadLimit-100)/len(line))...)
	status, data = c.uploadCSV("grande.csv", big, nil)
	require.Equal(t, http.StatusCreated, status, "arquivo no limite é aceito: %s", data)

	// Windows-1252 com vírgula.
	status, data = c.uploadCSV("latin1.csv", append([]byte("SKU,Nome,Categoria,Marca,Fornecedor\n01,Caf"), 0xe9, ',', 'C', 'a', 'f', 0xe9, 's', ',', 'M', ',', 'F'),
		map[string]string{"delimiter": ",", "encoding": "windows-1252"})
	require.Equal(t, http.StatusCreated, status, "%s", data)
	var latin ImportJob
	require.NoError(t, json.Unmarshal(data, &latin))
	assert.Equal(t, []string{"01", "Café", "Cafés", "M", "F"}, latin.Sample[0].Cells)

	// O job é da empresa: outra empresa ativa não o enxerga.
	job := c.createImport(string(valid))
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodPost, "/api/auth/company", map[string]string{"companyId": "aurora"}, nil))
	status, _ = c.do(http.MethodGet, "/api/imports/"+job.ID, nil)
	assert.Equal(t, http.StatusForbidden, status, "cabeçalho de empresa diferente da ativa")
	c.company = "aurora"
	status, _ = c.do(http.MethodGet, "/api/imports", nil)
	assert.Equal(t, http.StatusForbidden, status, "operadora no Aurora não tem IMPORT_VIEW")

	lucas := ta.login(t, "lucas@demo.prateleira.test")
	status, _ = lucas.uploadCSV("catalogo.csv", valid, nil)
	assert.Equal(t, http.StatusForbidden, status)
	var other int64
	require.NoError(t, ta.DB().Raw("SELECT count(*) FROM imports WHERE company_id = 'aurora'").Scan(&other).Error)
	assert.Zero(t, other)
}

func TestImports_CategoriasNovasEPermissoes(t *testing.T) {
	ta := newTestAPI(t)
	manager := ta.login(t, "mariana@demo.prateleira.test")
	planner := ta.login(t, "planogramador@demo.prateleira.test")
	approver := ta.login(t, "aprovador@demo.prateleira.test")
	db := ta.DB()

	status, _ := approver.do(http.MethodGet, "/api/imports", nil)
	assert.Equal(t, http.StatusForbidden, status)

	csv := "SKU;Nome;Categoria;Marca;Fornecedor;Largura;Altura;Profundidade\n" +
		"080123;Petisco crocante;Petiscos especiais;Casa da Serra;Mercantil;90;150;50"
	own := planner.createImport(csv)
	status, _, data := planner.validateMapping(own.ID, own.SuggestedMapping, true)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "FORBIDDEN", errorCode(t, data))
	assert.Contains(t, string(data), "cadastrar categorias")

	job := manager.createImport(csv)
	status, checked, _ := manager.validateMapping(job.ID, job.SuggestedMapping, true)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, 1, checked.Validation.Inserted)
	assert.True(t, *checked.CreateCategories)
	var detail ImportJob
	require.Equal(t, http.StatusOK, manager.doJSON(http.MethodGet, "/api/imports/"+job.ID, nil, &detail))
	assert.True(t, *detail.CreateCategories)

	// Quem executa também precisa poder cadastrar as categorias.
	status, _, data = planner.executeImport(job.ID, 1)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Contains(t, string(data), "cadastrar categorias")

	status, _, _ = manager.executeImport(job.ID, 1)
	require.Equal(t, http.StatusAccepted, status)
	assert.Equal(t, "completed", manager.waitImport(job.ID).Status)

	var category categoryRow
	require.NoError(t, db.Where("company_id = 'horizonte' AND name_key = ?", "petiscos especiais").First(&category).Error)
	assert.Equal(t, "Petiscos especiais", category.Name)
	assert.True(t, category.Active)
	var workspace struct {
		Categories       []string `json:"categories"`
		ActiveCategories []string `json:"activeCategories"`
	}
	require.Equal(t, http.StatusOK, manager.doJSON(http.MethodGet, "/api/workspace", nil, &workspace))
	assert.Equal(t, "Petiscos especiais", workspace.Categories[0], "categoria nova entra no início, como no mock")
	assert.Contains(t, workspace.ActiveCategories, "Petiscos especiais")
	product := importProduct(t, db, "horizonte", "080123")
	require.NotNil(t, product)
	assert.Equal(t, "Petiscos especiais", product.Category)
	assert.Equal(t, &Dimensions{Width: 90, Height: 150, Depth: 50}, product.product().Dimensions)

	// O planogramador executa a própria importação sem categorias novas.
	planned := planner.createImport(importHead + "\n080124;Petisco salgado;Petiscos especiais;Casa;Mercantil")
	status, _, _ = planner.validateMapping(planned.ID, planned.SuggestedMapping, false)
	require.Equal(t, http.StatusOK, status)
	status, _, _ = planner.executeImport(planned.ID, 1)
	require.Equal(t, http.StatusAccepted, status)
	assert.Equal(t, "completed", planner.waitImport(planned.ID).Status)
	assert.Equal(t, "Planogramador Demo", planned.CreatedBy)

	var notifications int64
	require.NoError(t, db.Raw("SELECT count(*) FROM notifications WHERE company_id = 'horizonte'").Scan(&notifications).Error)
	assert.EqualValues(t, 5, notifications, "o mock não registra atividade na importação")
}

func TestImports_WorkerPrazoEFalhaInesperada(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	db := ta.DB()

	// Prazo no futuro: o worker não pega o job.
	job := c.createImport(importHead + "\n000095;Produto agendado;Cafés;Marca;Origem")
	status, _, _ := c.validateMapping(job.ID, job.SuggestedMapping, false)
	require.Equal(t, http.StatusOK, status)
	require.NoError(t, db.Exec("UPDATE imports SET status = 'processing', due_at = now() + interval '1 hour' WHERE id = ?", job.ID).Error)
	processed, err := ta.processNextImport(context.Background())
	require.NoError(t, err)
	assert.False(t, processed)
	var current ImportJob
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/imports/"+job.ID, nil, &current))
	assert.Equal(t, "processing", current.Status)
	require.NoError(t, db.Exec("UPDATE imports SET due_at = now() - interval '1 second' WHERE id = ?", job.ID).Error)
	assert.Equal(t, "completed", c.waitImport(job.ID).Status)

	// Uma falha que a validação não prevê encerra o job em vez de repetir a
	// tentativa a cada ciclo.
	require.NoError(t, db.Exec("DROP TRIGGER IF EXISTS test_import_boom ON products").Error)
	require.NoError(t, db.Exec(`CREATE OR REPLACE FUNCTION test_import_boom() RETURNS trigger AS $$
		BEGIN IF NEW.sku = 'BOOM' THEN RAISE EXCEPTION 'falha simulada'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql`).Error)
	require.NoError(t, db.Exec("CREATE TRIGGER test_import_boom BEFORE INSERT ON products FOR EACH ROW EXECUTE FUNCTION test_import_boom()").Error)
	t.Cleanup(func() {
		db.Exec("DROP TRIGGER IF EXISTS test_import_boom ON products")
		db.Exec("DROP FUNCTION IF EXISTS test_import_boom()")
	})
	boom := c.createImport(importHead + "\nBOOM;Produto;Cafés;Marca;Origem\n000096;Outro;Cafés;Marca;Origem")
	status, _, _ = c.validateMapping(boom.ID, boom.SuggestedMapping, false)
	require.Equal(t, http.StatusOK, status)
	status, _, _ = c.executeImport(boom.ID, 1)
	require.Equal(t, http.StatusAccepted, status)
	failed := c.waitImport(boom.ID)
	assert.Equal(t, "failed", failed.Status)
	require.NotNil(t, failed.Failure)
	assert.Equal(t, importWriteFailed, *failed.Failure)
	assert.Nil(t, importProduct(t, db, "horizonte", "000096"), "a gravação é atômica")
}

func TestImports_GravacaoDetectaCatalogoAlterado(t *testing.T) {
	ta := newTestAPI(t)
	db := ta.DB()
	products, categories, err := importCatalog(db, "horizonte")
	require.NoError(t, err)
	var current productRow
	for _, p := range products {
		if p.SKU == "010001" {
			current = p
		}
	}
	require.NotEmpty(t, current.ID)
	job := importJobRow{CompanyID: "horizonte", Total: 1}
	fields := importProductFields{SKU: "010001", Name: "Novo", Category: "Refrigerantes", Brand: "M", Supplier: "F", Unit: "un", Active: true}

	// Versão diferente da lida: outra gravação passou na frente.
	stale := []importWrite{{line: 2, existing: &importExisting{ID: current.ID, UpdatedAt: current.UpdatedAt.Add(-time.Second)}, fields: fields}}
	err = db.Transaction(func(tx *gorm.DB) error {
		_, err := applyImport(tx, job, stale, categories, time.Now())
		return err
	})
	assert.ErrorIs(t, err, errImportCatalogChanged)

	// SKU inserido por outro pedido depois da validação: violação de unicidade.
	fields.SKU = "010002"
	duplicate := []importWrite{{line: 2, fields: fields}}
	err = db.Transaction(func(tx *gorm.DB) error {
		_, err := applyImport(tx, job, duplicate, categories, time.Now())
		return err
	})
	assert.ErrorIs(t, err, errImportCatalogChanged)

	// Com a versão certa, grava.
	fresh := []importWrite{{line: 2, existing: &importExisting{ID: current.ID, UpdatedAt: current.UpdatedAt}, fields: importProductFields{
		SKU: "010001", Name: "Novo", Category: "Refrigerantes", Brand: "M", Supplier: "F", Unit: "un", Active: true}}}
	var result importResult
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		var err error
		result, err = applyImport(tx, job, fresh, categories, time.Now())
		return err
	}))
	assert.Equal(t, importResult{Inserted: 0, Updated: 1, Skipped: 0}, result)
	assert.Equal(t, "Novo", importProduct(t, db, "horizonte", "010001").Name)
}
