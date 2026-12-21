package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Mapeamento e validação das linhas da importação. Porta fiel de
// src/mocks/imports/validation.ts, de mappingProblem (src/contracts/imports.ts)
// e do productFieldsSchema (src/contracts/catalog-validation.ts): mesmas
// mensagens por campo, na mesma ordem.

// importFieldOrder é a ordem de productImportFields no contrato.
var importFieldOrder = []string{
	"sku", "name", "category", "brand", "supplier", "ean", "unit", "width", "height", "depth", "active",
}

var importFieldLabels = map[string]string{
	"sku":      "SKU",
	"name":     "Nome do produto",
	"category": "Categoria",
	"brand":    "Marca",
	"supplier": "Fornecedor",
	"ean":      "Código de barras (GTIN)",
	"unit":     "Unidade",
	"width":    "Largura (mm)",
	"height":   "Altura (mm)",
	"depth":    "Profundidade (mm)",
	"active":   "Produto ativo",
}

var importRequiredFields = []string{"sku", "name", "category", "brand", "supplier"}

var importDimensionFields = []string{"width", "height", "depth"}

// importAliases são os cabeçalhos reconhecidos por campo, já normalizados (sem
// acento, minúsculos, só letras e dígitos).
var importAliases = map[string][]string{
	"sku":      {"sku", "codigo", "codprod", "codigoproduto", "codigodoproduto", "codigoerp"},
	"name":     {"nome", "produto", "nomeproduto", "nomedoproduto", "descricao", "descprod"},
	"category": {"categoria", "secao", "category"},
	"brand":    {"marca", "brand"},
	"supplier": {"fornecedor", "supplier"},
	"ean":      {"ean", "gtin", "codigodebarras", "codbarras", "codigodebarrasgtin"},
	"unit":     {"unidade", "un", "unit"},
	"width":    {"largura", "larguramm", "largmm", "width"},
	"height":   {"altura", "alturamm", "altmm", "height"},
	"depth":    {"profundidade", "profundidademm", "profmm", "depth"},
	"active":   {"ativo", "produtoativo", "status", "situacao"},
}

var importUnits = map[string]string{
	"un": "un", "unidade": "un", "kg": "kg", "quilograma": "kg", "l": "l", "litro": "l",
}

var importActiveValues = map[string]bool{
	"sim": true, "1": true, "true": true, "ativo": true,
	"nao": false, "0": false, "false": false, "inativo": false,
}

var (
	importHeaderJunk    = regexp.MustCompile(`[^a-z0-9]`)
	importDecimalComma  = regexp.MustCompile(`^\d+(?:,\d+)?$`)
	importDecimalPoint  = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
	importGTINPattern   = regexp.MustCompile(`^\d{8}$|^\d{12,14}$`)
	importMaxSafeNumber = float64(1<<53 - 1)
)

// importMapping é o ImportMapping do contrato: campo → coluna (zero-based).
type importMapping map[string]int

// MarshalJSON escreve os campos na ordem do contrato, como o mock. nil vira
// null (mapeamento ainda não validado).
func (m importMapping) MarshalJSON() ([]byte, error) {
	if m == nil {
		return []byte("null"), nil
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	first := true
	for _, field := range importFieldOrder {
		index, ok := m[field]
		if !ok {
			continue
		}
		if !first {
			buf.WriteByte(',')
		}
		first = false
		fmt.Fprintf(&buf, "%q:%d", field, index)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// suggestImportMapping é o suggestMapping do mock: para cada campo, a primeira
// coluna cujo cabeçalho normalizado está entre os apelidos.
func suggestImportMapping(columns []string) importMapping {
	headers := make([]string, len(columns))
	for i, column := range columns {
		headers[i] = importHeaderJunk.ReplaceAllString(normalize(column), "")
	}
	mapping := importMapping{}
	for _, field := range importFieldOrder {
		for i, header := range headers {
			if contains(importAliases[field], header) {
				mapping[field] = i
				break
			}
		}
	}
	return mapping
}

// importMappingProblem é o mappingProblem do contrato. "" quando válido.
func importMappingProblem(mapping importMapping, columnCount int) string {
	var missing []string
	for _, field := range importRequiredFields {
		if _, ok := mapping[field]; !ok {
			missing = append(missing, importFieldLabels[field])
		}
	}
	if len(missing) > 0 {
		return "Mapeie os campos obrigatórios: " + strings.Join(missing, ", ") + "."
	}
	seen := map[int]bool{}
	duplicate := false
	for _, index := range mapping {
		if index < 0 || index >= columnCount {
			return "Selecione apenas colunas existentes no arquivo."
		}
		duplicate = duplicate || seen[index]
		seen[index] = true
	}
	if duplicate {
		return "Cada coluna pode ser mapeada para apenas um campo."
	}
	mapped := 0
	for _, field := range importDimensionFields {
		if _, ok := mapping[field]; ok {
			mapped++
		}
	}
	if mapped > 0 && mapped != len(importDimensionFields) {
		return "Mapeie largura, altura e profundidade juntas."
	}
	return ""
}

// parseImportMapping lê o mapeamento como o z.partialRecord do mock: objeto só
// com campos do contrato e índices inteiros não negativos.
func parseImportMapping(raw json.RawMessage) (importMapping, bool) {
	if len(raw) == 0 || isJSONNull(raw) {
		return nil, false
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, false
	}
	mapping := importMapping{}
	for field, value := range entries {
		if _, known := importFieldLabels[field]; !known {
			return nil, false
		}
		index, ok := jsonSafeInteger(value)
		if !ok || index < 0 {
			return nil, false
		}
		mapping[field] = int(index)
	}
	return mapping, true
}

// jsonSafeInteger aceita um número JSON inteiro dentro do intervalo seguro do
// JavaScript, como z.number().int().
func jsonSafeInteger(raw json.RawMessage) (float64, bool) {
	var n float64
	if isJSONNull(raw) || json.Unmarshal(raw, &n) != nil {
		return 0, false
	}
	if n != math.Trunc(n) || math.Abs(n) > importMaxSafeNumber {
		return 0, false
	}
	return n, true
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// importValidGTIN é o validGtin do contrato: 8 ou 12 a 14 dígitos, com o dígito
// verificador do GS1.
func importValidGTIN(code string) bool {
	if !importGTINPattern.MatchString(code) {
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

// ---------------------------------------------------------------- linhas validadas

// importProductFields é o ProductFields do contrato, na ordem do
// productFieldsSchema (a mesma que o mock serializa).
type importProductFields struct {
	SKU        string      `json:"sku"`
	EAN        *string     `json:"ean"`
	Name       string      `json:"name"`
	Category   string      `json:"category"`
	Brand      string      `json:"brand"`
	Supplier   string      `json:"supplier"`
	Unit       string      `json:"unit"`
	Dimensions *Dimensions `json:"dimensions"`
	ImageID    *string     `json:"imageId"`
	Active     bool        `json:"active"`
}

func (f importProductFields) equal(other importProductFields) bool {
	sameText := func(a, b *string) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	sameDims := func(a, b *Dimensions) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	return f.SKU == other.SKU && sameText(f.EAN, other.EAN) && f.Name == other.Name &&
		f.Category == other.Category && f.Brand == other.Brand && f.Supplier == other.Supplier &&
		f.Unit == other.Unit && sameDims(f.Dimensions, other.Dimensions) &&
		sameText(f.ImageID, other.ImageID) && f.Active == other.Active
}

// importRowError é o ImportRowError do contrato. Field nil é um erro da linha
// inteira (quantidade de colunas).
type importRowError struct {
	Field   *string `json:"field"`
	Message string  `json:"message"`
}

// ImportRow é o ImportRow do contrato: a linha como a revisão exibe.
type ImportRow struct {
	Line     int                  `json:"line"`
	SKU      string               `json:"sku"`
	Name     string               `json:"name"`
	Category string               `json:"category"`
	Errors   []importRowError     `json:"errors"`
	Product  *importProductFields `json:"product"`
	Action   string               `json:"action"`
}

// importExisting identifica o produto que a linha atualiza, com a versão lida
// na validação. A gravação compara com o catálogo atual.
type importExisting struct {
	ID        string    `json:"id"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// importChecked é o CheckedRow do mock, guardado com o job (coluna checked).
type importChecked struct {
	View     ImportRow       `json:"view"`
	Existing *importExisting `json:"existing,omitempty"`
}

type importValidationInput struct {
	rows             []csvSample
	columns          []string
	mapping          importMapping
	options          csvOptions
	products         []productRow
	categories       []categoryRow
	createCategories bool
}

// validateImportRows é o validateProductRows do mock.
func validateImportRows(in importValidationInput) []importChecked {
	catalog := make(map[string]*productRow, len(in.products))
	gtins := make(map[string]string, len(in.products))
	for i := range in.products {
		product := &in.products[i]
		catalog[normalize(product.SKU)] = product
		if product.EAN != nil && *product.EAN != "" {
			gtins[*product.EAN] = product.ID
		}
	}
	categoryNames := make(map[string]*categoryRow, len(in.categories))
	for i := range in.categories {
		categoryNames[normalize(in.categories[i].Name)] = &in.categories[i]
	}
	newCategories := map[string]string{}

	// cell devolve a célula aparada do campo; false quando o campo não está
	// mapeado ou a linha não tem a coluna (undefined no mock).
	cell := func(row csvSample, field string) (string, bool) {
		index, ok := in.mapping[field]
		if !ok || index < 0 || index >= len(row.Cells) {
			return "", false
		}
		return importTrim(row.Cells[index]), true
	}

	matchedSKUs := make([]string, len(in.rows))
	gtinCells := make([]string, len(in.rows))
	for i, row := range in.rows {
		sku, _ := cell(row, "sku")
		matchedSKUs[i] = normalize(sku)
		gtinCells[i], _ = cell(row, "ean")
	}
	duplicateSKUs := importDuplicates(matchedSKUs)
	duplicateGTINs := importDuplicates(gtinCells)
	decimalPattern := importDecimalPoint
	if in.options.Decimal == "," {
		decimalPattern = importDecimalComma
	}

	checked := make([]importChecked, len(in.rows))
	for index, row := range in.rows {
		sku, _ := cell(row, "sku")
		name, _ := cell(row, "name")
		inputCategory, _ := cell(row, "category")
		categoryKey := normalize(inputCategory)
		matchedCategory := categoryNames[categoryKey]
		if in.createCategories && categoryKey != "" && matchedCategory == nil {
			if _, seen := newCategories[categoryKey]; !seen {
				newCategories[categoryKey] = inputCategory
			}
		}
		category, hasCategory := newCategories[categoryKey]
		if matchedCategory != nil {
			category, hasCategory = matchedCategory.Name, true
		}
		current := catalog[matchedSKUs[index]]
		currentID, currentCategory := "", ""
		if current != nil {
			currentID, currentCategory = current.ID, current.Category
		}

		mappedGTIN, gtinMapped := cell(row, "ean")
		var ean *string
		switch {
		case !gtinMapped:
			if current != nil && current.EAN != nil {
				value := *current.EAN
				ean = &value
			}
		case mappedGTIN != "":
			ean = &mappedGTIN
		}
		inputUnit, _ := cell(row, "unit")
		inputActive, _ := cell(row, "active")

		errs := []importRowError{}
		issue := func(field, message string) {
			var key *string
			if field != "" {
				key = &field
			}
			errs = append(errs, importRowError{Field: key, Message: message})
		}
		hasIssue := func(field string) bool {
			for _, e := range errs {
				if (e.Field == nil && field == "") || (e.Field != nil && *e.Field == field) {
					return true
				}
			}
			return false
		}

		if len(row.Cells) != len(in.columns) {
			issue("", fmt.Sprintf("A linha tem %d colunas e o cabeçalho tem %d.", len(row.Cells), len(in.columns)))
		}
		if duplicateSKUs[matchedSKUs[index]] {
			issue("sku", "SKU repetido no arquivo.")
		}
		if mappedGTIN != "" && duplicateGTINs[mappedGTIN] {
			issue("ean", "GTIN repetido no arquivo.")
		}
		if ean != nil && *ean != "" {
			if owner, ok := gtins[*ean]; ok && owner != currentID {
				issue("ean", "Este GTIN já pertence a outro SKU no catálogo.")
			}
		}
		if !hasCategory {
			if inputCategory != "" {
				issue("category", "Categoria não encontrada na empresa.")
			} else {
				issue("category", "Informe a categoria.")
			}
		} else if matchedCategory != nil && !allowsCategory(matchedCategory, currentCategory) {
			issue("category", "Categoria inativa para novos vínculos.")
		}

		unit, hasUnit := "un", true
		switch {
		case inputUnit != "":
			unit, hasUnit = importUnits[normalize(inputUnit)]
		case current != nil:
			unit = current.Unit
		}
		if !hasUnit || unit == "" {
			issue("unit", "Use un, kg ou l para a unidade.")
		}
		var active *bool
		switch {
		case inputActive != "":
			if value, ok := importActiveValues[normalize(inputActive)]; ok {
				active = &value
			}
		case current != nil:
			value := current.Active
			active = &value
		default:
			value := true
			active = &value
		}
		if active == nil {
			issue("active", "Use sim ou não para a situação do produto.")
		}

		var dimensions *Dimensions
		if current != nil {
			dimensions = current.product().Dimensions
		}
		if _, ok := in.mapping["width"]; ok {
			values := make([]string, len(importDimensionFields))
			blank := true
			for i, field := range importDimensionFields {
				values[i], _ = cell(row, field)
				blank = blank && values[i] == ""
			}
			if blank {
				dimensions = nil
			} else {
				measurements := make([]float64, len(values))
				for i, value := range values {
					if !decimalPattern.MatchString(value) {
						issue(importDimensionFields[i], fmt.Sprintf(
							"Informe a dimensão em milímetros com separador decimal %s.", in.options.Decimal))
						continue
					}
					measurements[i] = importNumber(strings.Replace(value, ",", ".", 1))
				}
				dimensions = &Dimensions{Width: measurements[0], Height: measurements[1], Depth: measurements[2]}
			}
		}

		brand, _ := cell(row, "brand")
		supplier, _ := cell(row, "supplier")
		var imageID *string
		if current != nil {
			imageID = current.ImageID
		}
		if !hasCategory {
			category = inputCategory
		}
		parsed, schemaIssues := importProductSchema(importProductCandidate{
			sku: sku, ean: ean, name: name, category: category, brand: brand, supplier: supplier,
			unit: unit, hasUnit: hasUnit, dimensions: dimensions, imageID: imageID, active: active,
		})
		for _, detail := range schemaIssues {
			if hasIssue(detail.field) {
				continue
			}
			issue(detail.field, detail.message)
		}

		view := ImportRow{Line: row.Line, SKU: sku, Name: name, Category: category, Errors: errs, Action: "invalid"}
		if len(schemaIssues) == 0 && len(errs) == 0 {
			view.Product = &parsed
			view.Action = "insert"
			if current != nil {
				view.Action = "update"
			}
		}
		checked[index] = importChecked{View: view}
		if current != nil {
			checked[index].Existing = &importExisting{ID: current.ID, UpdatedAt: current.UpdatedAt}
		}
	}
	return checked
}

// importDuplicates é o duplicateKeys do mock: valores repetidos, ignorando os
// vazios.
func importDuplicates(values []string) map[string]bool {
	seen := map[string]bool{}
	duplicates := map[string]bool{}
	for _, value := range values {
		if value == "" {
			continue
		}
		if seen[value] {
			duplicates[value] = true
		}
		seen[value] = true
	}
	return duplicates
}

// importNumber é o Number() do JavaScript para o texto já validado pelo padrão
// decimal. O único erro possível é de faixa, e nele ParseFloat devolve o mesmo
// que o JavaScript: Infinity acima do maior float64, 0 abaixo do menor.
func importNumber(text string) float64 {
	value, _ := strconv.ParseFloat(text, 64)
	return value
}

type importProductCandidate struct {
	sku, name, category, brand, supplier string
	ean                                  *string
	unit                                 string
	hasUnit                              bool
	dimensions                           *Dimensions
	imageID                              *string
	active                               *bool
}

type importSchemaIssue struct {
	field   string // "" quando o campo não é do mapeamento (imageId)
	message string
}

// importProductSchema reproduz o productFieldsSchema.safeParse do mock: devolve
// os campos aparados e os problemas na ordem do esquema, já com a mensagem que o
// mock exibe ("too_big" vira "Valor acima do limite permitido (N).").
func importProductSchema(c importProductCandidate) (importProductFields, []importSchemaIssue) {
	var issues []importSchemaIssue
	add := func(field, message string) { issues = append(issues, importSchemaIssue{field, message}) }
	tooBig := func(limit int) string { return fmt.Sprintf("Valor acima do limite permitido (%d).", limit) }
	text := func(field, value, empty string, limit int) string {
		value = importTrim(value)
		switch n := importTextLength(value); {
		case n < 1:
			add(field, empty)
		case n > limit:
			add(field, tooBig(limit))
		}
		return value
	}

	out := importProductFields{ImageID: c.imageID, Dimensions: c.dimensions, Unit: c.unit}
	out.SKU = text("sku", c.sku, "Informe o SKU.", 40)
	if c.ean != nil {
		value := importTrim(*c.ean)
		if !importValidGTIN(value) {
			add("ean", "Informe um GTIN válido, incluindo o dígito verificador.")
		}
		out.EAN = &value
	}
	out.Name = text("name", c.name, "Preencha este campo.", 120)
	out.Category = text("category", c.category, "Preencha este campo.", 120)
	out.Brand = text("brand", c.brand, "Preencha este campo.", 120)
	out.Supplier = text("supplier", c.supplier, "Preencha este campo.", 120)
	if !c.hasUnit || (c.unit != "un" && c.unit != "kg" && c.unit != "l") {
		add("unit", `Invalid option: expected one of "un"|"kg"|"l"`)
	}
	if c.dimensions != nil {
		values := []float64{c.dimensions.Width, c.dimensions.Height, c.dimensions.Depth}
		for i, value := range values {
			field := importDimensionFields[i]
			switch {
			case math.IsInf(value, 0) || math.IsNaN(value):
				add(field, "Invalid input: expected number, received "+importJSNumberName(value))
			case value <= 0:
				add(field, "Informe uma dimensão maior que zero.")
			case value > 30000:
				add(field, tooBig(30000))
			}
		}
	}
	if c.imageID != nil && *c.imageID == "" {
		add("", "Too small: expected string to have >=1 characters")
	}
	if c.active == nil {
		add("active", "Invalid input: expected boolean, received undefined")
	} else {
		out.Active = *c.active
	}
	return out, issues
}

func importJSNumberName(value float64) string {
	switch {
	case math.IsNaN(value):
		return "NaN"
	case value < 0:
		return "-Infinity"
	default:
		return "Infinity"
	}
}

// importValidationCounts resume a validação (ImportValidation sem a revisão).
func importValidationCounts(rows []importChecked) (inserted, updated, invalid int) {
	for _, row := range rows {
		switch row.View.Action {
		case "insert":
			inserted++
		case "update":
			updated++
		default:
			invalid++
		}
	}
	return inserted, updated, invalid
}

// importWrite é o writes() do mock: o que a linha válida grava.
type importWrite struct {
	line     int
	existing *importExisting
	fields   importProductFields
}

func importWrites(rows []importChecked) []importWrite {
	var out []importWrite
	for _, row := range rows {
		if row.View.Product != nil {
			out = append(out, importWrite{line: row.View.Line, existing: row.Existing, fields: *row.View.Product})
		}
	}
	return out
}

// sameImportWrites compara o planejado na validação com o que o catálogo atual
// produz (o JSON.stringify do mock). A versão do produto é comparada como
// instante, para não depender do fuso de quem leu.
func sameImportWrites(planned, current []importWrite) bool {
	if len(planned) != len(current) {
		return false
	}
	for i := range planned {
		a, b := planned[i], current[i]
		if a.line != b.line || (a.existing == nil) != (b.existing == nil) || !a.fields.equal(b.fields) {
			return false
		}
		if a.existing != nil && (a.existing.ID != b.existing.ID || !a.existing.UpdatedAt.Equal(b.existing.UpdatedAt)) {
			return false
		}
	}
	return true
}
