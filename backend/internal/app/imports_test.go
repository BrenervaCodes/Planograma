package app

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Casos de src/tests/csv.test.ts e src/tests/imports.test.ts, mais os detalhes
// do mock que a interface exibe (mensagens e números de linha).

var csvDefaults = csvOptions{Delimiter: ";", Decimal: ",", Encoding: "utf-8"}

func csvError(t *testing.T, data []byte, options csvOptions) string {
	t.Helper()
	_, _, err := readCSV(data, options)
	var invalid *csvFormatError
	require.ErrorAs(t, err, &invalid)
	return invalid.message
}

func TestReadCSV_BOMCRLFDelimitadoresAspasEMultilinha(t *testing.T) {
	csv := "\ufeffSKU;Nome;Marca\r\n\r\n00015;\"A;B\r\n\"\"Especial\"\"\";Loja\r\n00016;B;\r\n"
	columns, rows, err := readCSV([]byte(csv), csvDefaults)
	require.NoError(t, err)
	assert.Equal(t, []string{"SKU", "Nome", "Marca"}, columns)
	assert.Equal(t, []csvSample{
		{Line: 3, Cells: []string{"00015", "A;B\n\"Especial\"", "Loja"}},
		{Line: 5, Cells: []string{"00016", "B", ""}},
	}, rows)
}

func TestReadCSV_Windows1252ComVirgula(t *testing.T) {
	data := append([]byte("SKU,Nome\n01,Caf"), 233)
	options := csvOptions{Delimiter: ",", Decimal: ",", Encoding: "windows-1252"}
	_, rows, err := readCSV(data, options)
	require.NoError(t, err)
	assert.Equal(t, []string{"01", "Café"}, rows[0].Cells)
	assert.Contains(t, csvError(t, data, csvOptions{Delimiter: ",", Decimal: ",", Encoding: "utf-8"}), "codificação")

	// Os bytes sem caractere viram o controle C1 de mesmo número, como no
	// TextDecoder do navegador; o BOM não é tratado fora do UTF-8.
	_, rows, err = readCSV([]byte("SKU,Nome\n\x81,\xef\xbb\xbfx"), options)
	require.NoError(t, err)
	assert.Equal(t, []string{"\u0081", "ï»¿x"}, rows[0].Cells)
}

func TestReadCSV_ErrosEstruturais(t *testing.T) {
	assert.Contains(t, csvError(t, []byte("SKU;Nome\n00015;\"Descrição"), csvDefaults), "linha 2")
	assert.Contains(t, csvError(t, []byte("SKU,Nome\n01,Descrição"), csvDefaults), "delimitador")
	assert.Contains(t, csvError(t, []byte("SKU;Nome\n"), csvDefaults), "ao menos uma linha")
	assert.Equal(t, "Aspas inesperadas na linha 2.", csvError(t, []byte("SKU;Nome\n1;a\"b"), csvDefaults))
	assert.Equal(t, "Caractere após o fechamento das aspas na linha 3.",
		csvError(t, []byte("SKU;Nome\n1;\"a\nb\"c"), csvDefaults))
	assert.Equal(t, "O cabeçalho precisa ter colunas separadas pelo delimitador escolhido.",
		csvError(t, []byte(" ; \n1;2"), csvDefaults))

	// Espaços depois das aspas de fechamento são ignorados; linhas em branco não
	// contam como registro, mas contam na numeração.
	_, rows, err := readCSV([]byte("SKU;Nome\r\r\n\"1\"  ;x\n   \n2;y"), csvDefaults)
	require.NoError(t, err)
	assert.Equal(t, []csvSample{{Line: 3, Cells: []string{"1", "x"}}, {Line: 5, Cells: []string{"2", "y"}}}, rows)
}

func TestSuggestImportMapping_ApelidosDoCabecalho(t *testing.T) {
	columns := []string{"Código", "NOME DO PRODUTO", "Seção", "Marca", "Fornecedor", "GTIN", "UN", "LARGURA_MM", "Alt mm", "prof_mm", "Situação", "Marca"}
	assert.Equal(t, importMapping{
		"sku": 0, "name": 1, "category": 2, "brand": 3, "supplier": 4, "ean": 5, "unit": 6,
		"width": 7, "height": 8, "depth": 9, "active": 10,
	}, suggestImportMapping(columns))
	data, err := json.Marshal(suggestImportMapping([]string{"Fornecedor", "SKU"}))
	require.NoError(t, err)
	assert.JSONEq(t, `{"sku":1,"supplier":0}`, string(data))
	assert.Equal(t, `{"sku":1,"supplier":0}`, string(data), "campos na ordem do contrato")
}

func TestImportMappingProblem_MensagensDoContrato(t *testing.T) {
	required := importMapping{"sku": 0, "name": 1, "category": 2, "brand": 3, "supplier": 4}
	with := func(extra importMapping) importMapping {
		out := importMapping{}
		for k, v := range required {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	assert.Equal(t, "", importMappingProblem(required, 5))
	assert.Equal(t, "Mapeie os campos obrigatórios: Nome do produto, Fornecedor.",
		importMappingProblem(importMapping{"sku": 0, "category": 2, "brand": 3}, 5))
	assert.Equal(t, "Selecione apenas colunas existentes no arquivo.", importMappingProblem(with(importMapping{"ean": 5}), 5))
	assert.Equal(t, "Cada coluna pode ser mapeada para apenas um campo.", importMappingProblem(with(importMapping{"brand": 1}), 5))
	assert.Equal(t, "Mapeie largura, altura e profundidade juntas.", importMappingProblem(with(importMapping{"width": 5}), 8))
}

func TestParseImportMapping_ComoPartialRecord(t *testing.T) {
	mapping, ok := parseImportMapping(json.RawMessage(`{"sku":0,"name":-0,"width":2.0}`))
	assert.True(t, ok)
	assert.Equal(t, importMapping{"sku": 0, "name": 0, "width": 2}, mapping)
	for _, raw := range []string{`{"foo":1}`, `{"sku":-1}`, `{"sku":1.5}`, `{"sku":null}`, `{"sku":"1"}`, `[]`, `null`, ``, `{"sku":9007199254740992}`} {
		_, ok := parseImportMapping(json.RawMessage(raw))
		assert.False(t, ok, raw)
	}
}

func TestImportValidGTIN_DigitoVerificador(t *testing.T) {
	for _, code := range []string{"2000000001012", "96385074", "7891000100103", "012345678905", "00000000"} {
		assert.True(t, importValidGTIN(code), code)
	}
	for _, code := range []string{"2000000001013", "123", "1234567890", "789100010010a", "", " 96385074"} {
		assert.False(t, importValidGTIN(code), code)
	}
}

// importDemoCatalog é um recorte do catálogo de demonstração.
func importDemoCatalog() ([]productRow, []categoryRow) {
	ean := "2000000001012"
	w, h, d := 58.0, 115.0, 54.0
	image := "imagem-1"
	products := []productRow{
		{ID: "p1", SKU: "010001", EAN: &ean, Name: "Cola original 350 ml", Category: "Refrigerantes", Brand: "Boa Fonte",
			Supplier: "Distribuidora Boa Fonte", Unit: "un", Width: &w, Height: &h, Depth: &d, ImageID: &image, Active: true,
			UpdatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		{ID: "p2", SKU: "ABC-1", Name: "Café antigo", Category: "Antiga", Brand: "Serra", Supplier: "Coop", Unit: "kg",
			Active: false, UpdatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
	}
	categories := []categoryRow{
		{ID: "c1", Name: "Cafés", Active: true},
		{ID: "c2", Name: "Refrigerantes", Active: true},
		{ID: "c3", Name: "Antiga", Active: false},
	}
	return products, categories
}

func importCheckRows(t *testing.T, csv string, options csvOptions, createCategories bool) []importChecked {
	t.Helper()
	columns, rows, err := readCSV([]byte(csv), options)
	require.NoError(t, err)
	products, categories := importDemoCatalog()
	return validateImportRows(importValidationInput{
		rows: rows, columns: columns, mapping: suggestImportMapping(columns), options: options,
		products: products, categories: categories, createCategories: createCategories,
	})
}

func importMessages(row importChecked) []string {
	out := []string{}
	for _, e := range row.View.Errors {
		field := "null"
		if e.Field != nil {
			field = *e.Field
		}
		out = append(out, field+": "+e.Message)
	}
	return out
}

func TestValidateImportRows_InsereAtualizaEInvalida(t *testing.T) {
	csv := "SKU;NOME;CATEGORIA;MARCA;FORNECEDOR;LARGURA_MM;ALTURA_MM;PROFUNDIDADE_MM\n" +
		"000091;Novo café;cafes;Serra;Origem;72,5;130;45\n" +
		"010001;Produto revisado;Refrigerantes;Marca;Origem;81;120;40\n" +
		"000092;Produto inválido;Desconhecida;Serra;Origem;;;"
	rows := importCheckRows(t, csv, csvDefaults, false)
	require.Len(t, rows, 3)

	assert.Equal(t, "insert", rows[0].View.Action)
	assert.Nil(t, rows[0].Existing)
	assert.Equal(t, "Cafés", rows[0].View.Category, "a categoria é a cadastrada, não a digitada")
	assert.Equal(t, &Dimensions{Width: 72.5, Height: 130, Depth: 45}, rows[0].View.Product.Dimensions)
	assert.Equal(t, "un", rows[0].View.Product.Unit)
	assert.True(t, rows[0].View.Product.Active)

	assert.Equal(t, "update", rows[1].View.Action)
	assert.Equal(t, "p1", rows[1].Existing.ID)
	assert.Equal(t, "2000000001012", *rows[1].View.Product.EAN, "GTIN sem mapeamento preserva o atual")
	assert.Equal(t, "imagem-1", *rows[1].View.Product.ImageID)

	assert.Equal(t, "invalid", rows[2].View.Action)
	assert.Equal(t, 4, rows[2].View.Line)
	assert.Equal(t, []string{"category: Categoria não encontrada na empresa."}, importMessages(rows[2]))
	assert.Nil(t, rows[2].View.Product)

	inserted, updated, invalid := importValidationCounts(rows)
	assert.Equal(t, [3]int{1, 1, 1}, [3]int{inserted, updated, invalid})
}

func TestValidateImportRows_MensagensPorCampo(t *testing.T) {
	head := "SKU;Nome;Categoria;Marca;Fornecedor;EAN;Unidade;Ativo;Largura;Altura;Profundidade\n"
	rows := importCheckRows(t, head+
		"1;A;Cafés;M;F;7891000100103;un;sim;1,5;2;3\n"+
		"1;B;Cafés;M;F;7891000100103;caixa;talvez;1.5;0;40000\n"+
		"2;C;Antiga;M;F;2000000001012;kg;não;;;\n"+
		"abc-1;D;Antiga;;F;123;L;0;;;\n"+
		"3;;;M;F\n", csvDefaults, false)
	assert.Equal(t, []string{"sku: SKU repetido no arquivo.", "ean: GTIN repetido no arquivo."}, importMessages(rows[0]))
	assert.Equal(t, []string{
		"sku: SKU repetido no arquivo.", "ean: GTIN repetido no arquivo.", "unit: Use un, kg ou l para a unidade.",
		"active: Use sim ou não para a situação do produto.",
		"width: Informe a dimensão em milímetros com separador decimal ,.",
		"height: Informe uma dimensão maior que zero.", "depth: Valor acima do limite permitido (30000).",
	}, importMessages(rows[1]))
	assert.Equal(t, []string{
		"ean: Este GTIN já pertence a outro SKU no catálogo.", "category: Categoria inativa para novos vínculos.",
	}, importMessages(rows[2]))
	// A categoria inativa vale para o produto que já a usa; o SKU casa sem
	// acento e caixa.
	assert.Equal(t, []string{
		"ean: Informe um GTIN válido, incluindo o dígito verificador.", "brand: Preencha este campo.",
	}, importMessages(rows[3]))
	assert.Equal(t, "p2", rows[3].Existing.ID)
	assert.Equal(t, []string{
		"null: A linha tem 5 colunas e o cabeçalho tem 11.", "category: Informe a categoria.", "name: Preencha este campo.",
	}, importMessages(rows[4]))
}

func TestValidateImportRows_LimitesDeTamanhoEmCodePoints(t *testing.T) {
	long := func(s string, n int) string {
		out := ""
		for range n {
			out += s
		}
		return out
	}
	head := "SKU;Nome;Categoria;Marca;Fornecedor\n"
	rows := importCheckRows(t, head+
		long("😀", 40)+";"+long("é", 120)+";Cafés;M;F\n"+
		long("1", 41)+";"+long("x", 121)+";Cafés;M;F\n", csvDefaults, false)
	assert.Equal(t, "insert", rows[0].View.Action, "zod mede em code points")
	assert.Equal(t, []string{
		"sku: Valor acima do limite permitido (40).", "name: Valor acima do limite permitido (120).",
	}, importMessages(rows[1]))
}

func TestValidateImportRows_CategoriasNovas(t *testing.T) {
	csv := "SKU;Nome;Categoria;Marca;Fornecedor\n" +
		"080123;Petisco;Petiscos especiais;Casa;Mercantil\n" +
		"080124;Outro;PETISCOS ESPECIAIS;Casa;Mercantil\n" +
		"080125;Bebida;Cafés;Casa;Mercantil\n"
	without := importCheckRows(t, csv, csvDefaults, false)
	assert.Equal(t, []string{"category: Categoria não encontrada na empresa."}, importMessages(without[0]))

	with := importCheckRows(t, csv, csvDefaults, true)
	for _, row := range with[:2] {
		assert.Equal(t, "insert", row.View.Action)
		assert.Equal(t, "Petiscos especiais", row.View.Product.Category, "a grafia é a da primeira linha")
	}
	assert.Equal(t, "Cafés", with[2].View.Product.Category)
}

func TestValidateImportRows_DecimalComPontoEGTINVazio(t *testing.T) {
	options := csvOptions{Delimiter: ",", Decimal: ".", Encoding: "utf-8"}
	rows := importCheckRows(t, "SKU,Nome,Categoria,Marca,Fornecedor,EAN,Largura,Altura,Profundidade\n"+
		"010001,Cola,Refrigerantes,M,F,,72.5,007,1\n"+
		"000093,Novo,Cafés,M,F,,\"72,5\",1,1\n", options, false)
	require.Equal(t, "update", rows[0].View.Action)
	assert.Nil(t, rows[0].View.Product.EAN, "GTIN mapeado e vazio limpa o código")
	assert.Equal(t, &Dimensions{Width: 72.5, Height: 7, Depth: 1}, rows[0].View.Product.Dimensions)
	assert.Equal(t, []string{"width: Informe a dimensão em milímetros com separador decimal .."}, importMessages(rows[1]))
}

func TestImportNumber_ComoNumberDoJavaScript(t *testing.T) {
	assert.Equal(t, 72.5, importNumber("72.5"))
	huge := ""
	for range 400 {
		huge += "9"
	}
	assert.True(t, math.IsInf(importNumber(huge), 1))
	rows := importCheckRows(t, "SKU;Nome;Categoria;Marca;Fornecedor;Largura;Altura;Profundidade\n1;A;Cafés;M;F;"+huge+";1;1\n", csvDefaults, false)
	assert.Equal(t, []string{"width: Invalid input: expected number, received Infinity"}, importMessages(rows[0]))
}

func TestSameImportWrites_DetectaVersaoDoProduto(t *testing.T) {
	csv := "SKU;Nome;Categoria;Marca;Fornecedor\n010001;Nome do CSV;Refrigerantes;Importada;Origem\n"
	planned := importWrites(importCheckRows(t, csv, csvDefaults, false))
	assert.True(t, sameImportWrites(planned, importWrites(importCheckRows(t, csv, csvDefaults, false))))

	// A mesma versão lida em outro fuso continua igual.
	again := importWrites(importCheckRows(t, csv, csvDefaults, false))
	again[0].existing.UpdatedAt = again[0].existing.UpdatedAt.In(time.FixedZone("BRT", -3*3600))
	assert.True(t, sameImportWrites(planned, again))

	again[0].existing.UpdatedAt = again[0].existing.UpdatedAt.Add(time.Microsecond)
	assert.False(t, sameImportWrites(planned, again), "produto editado depois da validação")
	assert.False(t, sameImportWrites(planned, nil))
}

func TestImportJSNumber_ParametroRevision(t *testing.T) {
	for text, want := range map[string]float64{"1": 1, " 2 ": 2, "1.0": 1, "1e0": 1, "0x1F": 31, "": 0, "+3": 3, ".5": 0.5} {
		assert.Equal(t, want, importJSNumber(text), text)
	}
	for _, text := range []string{"abc", "1_0", "1a", "0x"} {
		assert.True(t, math.IsNaN(importJSNumber(text)), text)
	}
}
