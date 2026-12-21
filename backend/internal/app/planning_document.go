package app

import (
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Documento do planograma (src/contracts/planning.ts e docs/PLANOGRAM_SCHEMA.md)
// e a leitura dos corpos de escrita, porte de src/contracts/planning-validation.ts.
//
// A validação segue o zod dos mocks: campo ausente e null são diferentes quando o
// schema usa .optional() (aceita só ausente) ou .nullable() (exige a chave);
// textos com .trim() chegam aparados; .min/.max contam unidades UTF-16; inteiros
// são números inteiros seguros, inclusive quando chegam como 2.0.

// DraftSource é a origem por cópia (DraftOrigin com kind "copy").
type DraftSource struct {
	Kind        string `json:"kind"`
	StoreID     string `json:"storeId"`
	PlanogramID string `json:"planogramId"`
	Revision    int    `json:"revision"`
}

// DraftEquipmentGeometry é a cópia da geometria gravada no documento.
type DraftEquipmentGeometry struct {
	Revision   string          `json:"revision"`
	Dimensions Dimensions      `json:"dimensions"`
	Modules    []FixtureModule `json:"modules"`
}

// DraftEquipment é a estrutura do planograma. Modelo, alocação, corredor e
// posição só existem nos documentos criados a partir de uma alocação.
type DraftEquipment struct {
	FixtureID    string                 `json:"fixtureId,omitempty"`
	AssignmentID string                 `json:"assignmentId,omitempty"`
	Name         string                 `json:"name"`
	Aisle        string                 `json:"aisle,omitempty"`
	Position     string                 `json:"position,omitempty"`
	Geometry     DraftEquipmentGeometry `json:"geometry"`
}

// PlacementProduct são as medidas registradas na exposição: a gravação conserva
// as já registradas mesmo que o cadastro do produto mude.
type PlacementProduct struct {
	SKU        string     `json:"sku"`
	Name       string     `json:"name"`
	Dimensions Dimensions `json:"dimensions"`
}

// Placement é uma exposição do rascunho.
type Placement struct {
	ID        string           `json:"id"`
	ProductID string           `json:"productId"`
	ShelfID   string           `json:"shelfId"`
	X         float64          `json:"x"`
	Rotation  int              `json:"rotation"`
	Facings   int              `json:"facings"`
	Rows      int              `json:"rows"`
	Stacks    int              `json:"stacks"`
	Product   PlacementProduct `json:"product"`
}

// DraftDocument é o documento gravado em planograms.document.
type DraftDocument struct {
	SchemaVersion int            `json:"schemaVersion"`
	Units         string         `json:"units"`
	Revision      int            `json:"revision"`
	StoreID       string         `json:"storeId"`
	Equipment     DraftEquipment `json:"equipment"`
	Placements    []Placement    `json:"placements"`
	Source        *DraftSource   `json:"source,omitempty"`
}

// PlanogramDraft é a resposta do editor: documento e metadados do planograma.
type PlanogramDraft struct {
	Planogram     Planogram     `json:"planogram"`
	Document      DraftDocument `json:"document"`
	ProjectStatus string        `json:"projectStatus,omitempty"`
}

// PlanogramReference é um planograma salvo que pode servir de origem da cópia.
type PlanogramReference struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Code      string    `json:"code"`
	UpdatedAt time.Time `json:"updatedAt"`
	Revision  int       `json:"revision"`
}

// decodeDraftDocument lê o documento gravado, garantindo listas não nulas.
func decodeDraftDocument(raw json.RawMessage) (DraftDocument, error) {
	var doc DraftDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return DraftDocument{}, err
	}
	doc.normalize()
	return doc, nil
}

// normalize troca listas nulas por vazias (o contrato usa [] e nunca null).
func (d *DraftDocument) normalize() {
	if d.Placements == nil {
		d.Placements = []Placement{}
	}
	d.Equipment.Geometry.Modules = draftModulesNonNil(d.Equipment.Geometry.Modules)
}

func draftModulesNonNil(modules []FixtureModule) []FixtureModule {
	if modules == nil {
		return []FixtureModule{}
	}
	for i := range modules {
		if modules[i].Shelves == nil {
			modules[i].Shelves = []FixtureShelf{}
		}
	}
	return modules
}

// draftCloneModules copia a geometria (as prateleiras inclusive).
func draftCloneModules(modules []FixtureModule) []FixtureModule {
	out := make([]FixtureModule, len(modules))
	for i, module := range modules {
		out[i] = module
		out[i].Shelves = append([]FixtureShelf{}, module.Shelves...)
		for j, shelf := range out[i].Shelves {
			if shelf.CapacityKg != nil {
				capacity := *shelf.CapacityKg
				out[i].Shelves[j].CapacityKg = &capacity
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- leitura de campos

// planningKey é o `key` do schema: texto de 1 a 150 unidades, sem aparar.
func planningKey(p *string) (string, bool) {
	if p == nil || draftTextLen(*p) < 1 || draftTextLen(*p) > 150 {
		return "", false
	}
	return *p, true
}

// planningText apara e confere o tamanho (z.string().trim().min().max()).
func planningText(p *string, minLen, maxLen int) (string, bool) {
	if p == nil {
		return "", false
	}
	value := draftTrim(*p)
	n := draftTextLen(value)
	return value, n >= minLen && n <= maxLen
}

// planningOptionalKey é key.optional(): ausente vale; null ou inválido, não.
func planningOptionalKey(field Optional[*string]) (*string, bool) {
	if !field.Set {
		return nil, true
	}
	value, ok := planningKey(field.Value)
	if !ok {
		return nil, false
	}
	return &value, true
}

// planningMaxSafeInteger é Number.MAX_SAFE_INTEGER.
const planningMaxSafeInteger = 1<<53 - 1

// planningInt é z.number().int() com mínimo e máximo inclusivos.
func planningInt(p *float64, minValue, maxValue float64) (int, bool) {
	if p == nil {
		return 0, false
	}
	v := *p
	if !draftFinite(v) || v != math.Trunc(v) || math.Abs(v) > planningMaxSafeInteger || v < minValue || v > maxValue {
		return 0, false
	}
	return int(v), true
}

// planningRevision é z.number().int().positive().
func planningRevision(p *float64) (int, bool) { return planningInt(p, 1, planningMaxSafeInteger) }

// planningNumber é z.number(): só exige um número.
func planningNumber(p *float64) (float64, bool) {
	if p == nil || !draftFinite(*p) {
		return 0, false
	}
	return *p, true
}

var planningDatePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// planningDate é a data do projeto: texto vazio ou data ISO válida (z.iso.date()).
func planningDate(p *string) (string, bool) {
	if p == nil {
		return "", false
	}
	if *p == "" {
		return "", true
	}
	if !planningDatePattern.MatchString(*p) {
		return "", false
	}
	if _, err := time.Parse(time.DateOnly, *p); err != nil {
		return "", false
	}
	return *p, true
}

// planningJSNumber é Number(texto) do JavaScript, usado na revisão da exclusão,
// que vem na query: aparado, vazio vale 0, aceita decimal, expoente, 0x/0o/0b e
// Infinity; o resto vira NaN.
func planningJSNumber(text string) float64 {
	s := draftTrim(text)
	if s == "" {
		return 0
	}
	switch s {
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if len(s) > 2 && s[0] == '0' {
		base := 0
		switch s[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			if strings.ContainsAny(s[2:], "_+-") {
				return math.NaN()
			}
			v, err := strconv.ParseUint(s[2:], base, 64)
			if err != nil {
				return math.NaN()
			}
			return float64(v)
		}
	}
	if !planningDecimalPattern.MatchString(s) {
		return math.NaN()
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		// Fora do alcance do float64: o JavaScript devolve ±Infinity ou 0.
		if errors.Is(err, strconv.ErrRange) {
			return v
		}
		return math.NaN()
	}
	return v
}

var planningDecimalPattern = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

// ---------------------------------------------------------------- projeto

var projectPriorities = map[string]bool{"low": true, "normal": true, "high": true}
var projectStatuses = map[string]bool{"planned": true, "in_progress": true, "completed": true, "archived": true}

type projectBody struct {
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	Objective   *string   `json:"objective"`
	Category    *string   `json:"category"`
	StoreIDs    *[]string `json:"storeIds"`
	ClusterIDs  *[]string `json:"clusterIds"`
	Owners      *[]string `json:"owners"`
	Priority    *string   `json:"priority"`
	Status      *string   `json:"status"`
	StartDate   *string   `json:"startDate"`
	DueDate     *string   `json:"dueDate"`
	Revision    *float64  `json:"revision"`
}

// projectFields é o ProjectFields validado (projectFieldsSchema).
type projectFields struct {
	Name, Description, Objective, Category string
	StoreIDs, ClusterIDs, Owners           []string
	Priority, Status, StartDate, DueDate   string
	Revision                               int
}

func (b *projectBody) parse(update bool) (projectFields, bool) {
	var f projectFields
	var ok [8]bool
	f.Name, ok[0] = planningText(b.Name, 1, 120)
	f.Description, ok[1] = planningText(b.Description, 0, 1000)
	f.Objective, ok[2] = planningText(b.Objective, 0, 500)
	f.Category, ok[3] = planningText(b.Category, 1, 120)
	f.StartDate, ok[4] = planningDate(b.StartDate)
	f.DueDate, ok[5] = planningDate(b.DueDate)
	ok[6] = b.Priority != nil && projectPriorities[*b.Priority]
	ok[7] = b.Status != nil && projectStatuses[*b.Status]
	for _, valid := range ok {
		if !valid {
			return projectFields{}, false
		}
	}
	f.Priority, f.Status = *b.Priority, *b.Status

	keys := func(p *[]string, minItems int) ([]string, bool) {
		if p == nil || len(*p) < minItems {
			return nil, false
		}
		for _, item := range *p {
			if _, valid := planningKey(&item); !valid {
				return nil, false
			}
		}
		return *p, true
	}
	var valid bool
	if f.StoreIDs, valid = keys(b.StoreIDs, 1); !valid {
		return projectFields{}, false
	}
	if f.ClusterIDs, valid = keys(b.ClusterIDs, 0); !valid {
		return projectFields{}, false
	}
	if b.Owners == nil || len(*b.Owners) < 1 {
		return projectFields{}, false
	}
	for _, owner := range *b.Owners {
		if n := draftTextLen(owner); n < 1 || n > 120 {
			return projectFields{}, false
		}
	}
	f.Owners = *b.Owners
	if update {
		if f.Revision, valid = planningRevision(b.Revision); !valid {
			return projectFields{}, false
		}
	}
	return f, true
}

// unique remove repetidos preservando a primeira ocorrência ([...new Set()]).
func planningUnique(items []string) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}

// ---------------------------------------------------------------- criação do rascunho

type draftOriginBody struct {
	Kind        *string  `json:"kind"`
	StoreID     *string  `json:"storeId"`
	PlanogramID *string  `json:"planogramId"`
	Revision    *float64 `json:"revision"`
}

type draftCreateBody struct {
	Name         *string                    `json:"name"`
	ProjectID    Optional[*string]          `json:"projectId"`
	StoreID      *string                    `json:"storeId"`
	Category     Optional[*string]          `json:"category"`
	Origin       Optional[*draftOriginBody] `json:"origin"`
	AssignmentID Optional[*string]          `json:"assignmentId"`
}

// draftCreate é o DraftCreate validado: modelo vazio, cópia (Source) ou, no
// cadastro anterior, alocação (AssignmentID).
type draftCreate struct {
	Name         string
	ProjectID    *string
	StoreID      string
	Category     string
	Blank        bool
	Source       *DraftSource
	AssignmentID string
}

// parse reproduz draftCreateSchema: a união entre { category, origin } e
// { assignmentId }, cada variante proibindo os campos da outra.
func (b *draftCreateBody) parse() (draftCreate, bool) {
	var c draftCreate
	var ok bool
	if c.Name, ok = planningText(b.Name, 1, 120); !ok {
		return draftCreate{}, false
	}
	if c.ProjectID, ok = planningOptionalKey(b.ProjectID); !ok {
		return draftCreate{}, false
	}
	if c.StoreID, ok = planningKey(b.StoreID); !ok {
		return draftCreate{}, false
	}

	if !b.AssignmentID.Set {
		// Variante com categoria e origem.
		if !b.Category.Set || !b.Origin.Set || b.Origin.Value == nil {
			return draftCreate{}, false
		}
		if c.Category, ok = planningText(b.Category.Value, 1, 120); !ok {
			return draftCreate{}, false
		}
		origin := b.Origin.Value
		if origin.Kind == nil {
			return draftCreate{}, false
		}
		switch *origin.Kind {
		case "blank":
			c.Blank = true
		case "copy":
			source := DraftSource{Kind: "copy"}
			var valid [3]bool
			source.StoreID, valid[0] = planningKey(origin.StoreID)
			source.PlanogramID, valid[1] = planningKey(origin.PlanogramID)
			source.Revision, valid[2] = planningRevision(origin.Revision)
			if !valid[0] || !valid[1] || !valid[2] {
				return draftCreate{}, false
			}
			c.Source = &source
		default:
			return draftCreate{}, false
		}
		return c, true
	}

	// Variante do cadastro anterior, por alocação.
	if b.Category.Set || b.Origin.Set {
		return draftCreate{}, false
	}
	if c.AssignmentID, ok = planningKey(b.AssignmentID.Value); !ok {
		return draftCreate{}, false
	}
	return c, true
}

// ---------------------------------------------------------------- gravação do rascunho

type draftShelfBody struct {
	ID         *string            `json:"id"`
	Name       *string            `json:"name"`
	X          *float64           `json:"x"`
	Elevation  *float64           `json:"elevation"`
	Width      *float64           `json:"width"`
	Depth      *float64           `json:"depth"`
	Thickness  *float64           `json:"thickness"`
	CapacityKg Optional[*float64] `json:"capacityKg"`
}

type draftModuleBody struct {
	ID      *string           `json:"id"`
	Name    *string           `json:"name"`
	X       *float64          `json:"x"`
	Width   *float64          `json:"width"`
	Height  *float64          `json:"height"`
	Depth   *float64          `json:"depth"`
	Shelves *[]draftShelfBody `json:"shelves"`
}

type draftDimensionsBody struct {
	Width  *float64 `json:"width"`
	Height *float64 `json:"height"`
	Depth  *float64 `json:"depth"`
}

type draftGeometryBody struct {
	Dimensions *draftDimensionsBody `json:"dimensions"`
	Modules    *[]draftModuleBody   `json:"modules"`
}

type draftPlacementBody struct {
	ID         *string           `json:"id"`
	ProductID  *string           `json:"productId"`
	ShelfID    *string           `json:"shelfId"`
	CopiedFrom Optional[*string] `json:"copiedFrom"`
	X          *float64          `json:"x"`
	Rotation   *float64          `json:"rotation"`
	Facings    *float64          `json:"facings"`
	Rows       *float64          `json:"rows"`
	Stacks     *float64          `json:"stacks"`
}

type draftWriteBody struct {
	Revision   *float64                     `json:"revision"`
	Geometry   Optional[*draftGeometryBody] `json:"geometry"`
	Placements *[]draftPlacementBody        `json:"placements"`
}

// draftPlacementWrite é a exposição enviada (sem as medidas do produto).
type draftPlacementWrite struct {
	Placement  // Product fica vazio: o serviço registra as medidas
	CopiedFrom string
}

// draftWrite é o DraftWrite validado (draftWriteSchema).
type draftWrite struct {
	Revision   int
	Geometry   *DraftEquipmentGeometry // sem revisão: o serviço gera uma nova
	Placements []draftPlacementWrite
}

func parseDraftModules(body []draftModuleBody) ([]FixtureModule, bool) {
	modules := make([]FixtureModule, len(body))
	for i, m := range body {
		var ok [6]bool
		var module FixtureModule
		module.ID, ok[0] = planningKey(m.ID)
		module.Name, ok[1] = planningText(m.Name, 1, 80)
		module.X, ok[2] = planningNumber(m.X)
		module.Width, ok[3] = planningNumber(m.Width)
		module.Height, ok[4] = planningNumber(m.Height)
		module.Depth, ok[5] = planningNumber(m.Depth)
		for _, valid := range ok {
			if !valid {
				return nil, false
			}
		}
		if m.Shelves == nil {
			return nil, false
		}
		module.Shelves = make([]FixtureShelf, len(*m.Shelves))
		for j, s := range *m.Shelves {
			var shelfOK [7]bool
			var shelf FixtureShelf
			shelf.ID, shelfOK[0] = planningKey(s.ID)
			shelf.Name, shelfOK[1] = planningText(s.Name, 1, 80)
			shelf.X, shelfOK[2] = planningNumber(s.X)
			shelf.Elevation, shelfOK[3] = planningNumber(s.Elevation)
			shelf.Width, shelfOK[4] = planningNumber(s.Width)
			shelf.Depth, shelfOK[5] = planningNumber(s.Depth)
			shelf.Thickness, shelfOK[6] = planningNumber(s.Thickness)
			for _, valid := range shelfOK {
				if !valid {
					return nil, false
				}
			}
			// z.number().nullable(): a chave é obrigatória e aceita null.
			if !s.CapacityKg.Set {
				return nil, false
			}
			if s.CapacityKg.Value != nil {
				capacity, valid := planningNumber(s.CapacityKg.Value)
				if !valid {
					return nil, false
				}
				shelf.CapacityKg = &capacity
			}
			module.Shelves[j] = shelf
		}
		modules[i] = module
	}
	return modules, true
}

func (b *draftWriteBody) parse() (draftWrite, bool) {
	var w draftWrite
	var ok bool
	if w.Revision, ok = planningRevision(b.Revision); !ok {
		return draftWrite{}, false
	}
	if b.Geometry.Set {
		g := b.Geometry.Value
		if g == nil || g.Dimensions == nil || g.Modules == nil {
			return draftWrite{}, false
		}
		var dims Dimensions
		var valid [3]bool
		dims.Width, valid[0] = planningNumber(g.Dimensions.Width)
		dims.Height, valid[1] = planningNumber(g.Dimensions.Height)
		dims.Depth, valid[2] = planningNumber(g.Dimensions.Depth)
		if !valid[0] || !valid[1] || !valid[2] {
			return draftWrite{}, false
		}
		modules, valid2 := parseDraftModules(*g.Modules)
		if !valid2 {
			return draftWrite{}, false
		}
		w.Geometry = &DraftEquipmentGeometry{Dimensions: dims, Modules: modules}
	}
	if b.Placements == nil || len(*b.Placements) > maxDraftPlacements {
		return draftWrite{}, false
	}
	w.Placements = make([]draftPlacementWrite, len(*b.Placements))
	for i, p := range *b.Placements {
		var item draftPlacementWrite
		var valid [7]bool
		item.ID, valid[0] = planningKey(p.ID)
		item.ProductID, valid[1] = planningKey(p.ProductID)
		item.ShelfID, valid[2] = planningKey(p.ShelfID)
		item.Facings, valid[3] = planningInt(p.Facings, 1, maxDraftPlacementCount)
		item.Rows, valid[4] = planningInt(p.Rows, 1, maxDraftPlacementCount)
		item.Stacks, valid[5] = planningInt(p.Stacks, 1, maxDraftPlacementCount)
		if p.X != nil && draftFinite(*p.X) && *p.X >= 0 && *p.X <= maxDraftMeasurement {
			item.X, valid[6] = *p.X+0, true // +0 troca -0 por 0, como o JSON.stringify
		}
		for _, v := range valid {
			if !v {
				return draftWrite{}, false
			}
		}
		if p.Rotation == nil || (*p.Rotation != 0 && *p.Rotation != 90) {
			return draftWrite{}, false
		}
		item.Rotation = int(*p.Rotation)
		copied, valid2 := planningOptionalKey(p.CopiedFrom)
		if !valid2 {
			return draftWrite{}, false
		}
		if copied != nil {
			item.CopiedFrom = *copied
		}
		w.Placements[i] = item
	}
	return w, true
}

// draftRevisionBody é o { revision } de reabrir, duplicar (com name) e enviar
// para aprovação.
type draftRevisionBody struct {
	Revision *float64 `json:"revision"`
	Name     *string  `json:"name"`
}
