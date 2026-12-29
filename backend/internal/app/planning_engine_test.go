package app

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Casos de src/tests/planning.test.ts para o porte do motor (layoutIssue,
// geometryError, draftBounds) e para a leitura dos corpos (zod).

func draftCaixa(id, shelfID string, x float64) Placement {
	return Placement{
		ID: id, ProductID: "product", ShelfID: shelfID, X: x, Rotation: 0, Facings: 1, Rows: 1, Stacks: 1,
		Product: PlacementProduct{SKU: "P-01", Name: "Caixa", Dimensions: Dimensions{Width: 30.2, Height: 40, Depth: 20.5}},
	}
}

func TestDraftLayoutIssue_PrecisaoDecimalRotacaoEColisoes(t *testing.T) {
	lower := FixtureShelf{ID: "lower", Name: "Inferior", X: 5, Elevation: 10, Thickness: 2, Depth: 50, Width: 200}
	upper := lower
	upper.ID, upper.X, upper.Width, upper.Elevation = "upper", 50, 150, 90
	shelves := draftShelfIndex([]FixtureModule{{
		ID: "module", Name: "Módulo", X: 10, Width: 240, Height: 240, Depth: 100, Shelves: []FixtureShelf{lower, upper},
	}})
	placement := draftCaixa("a", "lower", 0.1)
	with := func(change func(*Placement)) Placement {
		p := placement
		change(&p)
		return p
	}

	assert.Empty(t, draftLayoutIssue(shelves, []Placement{placement, with(func(p *Placement) { p.ID, p.X = "b", 30.3 })}))
	assert.Contains(t, draftLayoutIssue(shelves, []Placement{placement, with(func(p *Placement) { p.ID, p.X = "b", 30.29 })}), "sobrepõe")
	assert.Contains(t, draftLayoutIssue(shelves, []Placement{with(func(p *Placement) { p.X, p.Stacks = 50, 2 })}), "altura")
	assert.Contains(t, draftLayoutIssue(shelves, []Placement{with(func(p *Placement) { p.X = 190 })}), "largura")
	assert.Contains(t, draftLayoutIssue(shelves, []Placement{with(func(p *Placement) { p.Rotation, p.Rows = 90, 2 })}), "profundidade")

	assert.Equal(t, "A prateleira de Caixa está indisponível.", draftLayoutIssue(shelves, []Placement{with(func(p *Placement) { p.ShelfID = "x" })}))
	assert.Equal(t, "Há identificadores de exposição duplicados.", draftLayoutIssue(shelves, []Placement{placement, placement}))
	assert.Equal(t, "Use inteiros de 1 a 100 para frentes, fileiras e pilhas de Caixa.",
		draftLayoutIssue(shelves, []Placement{with(func(p *Placement) { p.Facings = 101 })}))
	assert.Equal(t, "Informe uma posição horizontal válida para Caixa, com até duas casas decimais.",
		draftLayoutIssue(shelves, []Placement{with(func(p *Placement) { p.X = 0.123 })}))
	assert.Equal(t, "Revise as dimensões de Caixa no catálogo.",
		draftLayoutIssue(shelves, []Placement{with(func(p *Placement) { p.Product.Dimensions.Height = 0.001 })}))

	many := make([]Placement, maxDraftPlacements+1)
	assert.Equal(t, "O rascunho aceita até 500 exposições.", draftLayoutIssue(shelves, many))
}

func TestDraftLayoutIssue_FrentesEAlturaLivreComPrateleiraParcial(t *testing.T) {
	// Disposição de setPlacementFacings(previous, 'middle', 5) no teste do editor.
	source := FixtureShelf{ID: "source", Name: "Base", Elevation: 0, Thickness: 2, Width: 250, Depth: 80}
	module := FixtureModule{ID: "module", Name: "Módulo", Width: 250, Height: 200, Depth: 80, Shelves: []FixtureShelf{source}}
	left := draftCaixa("left", "source", 8.1)
	left.Facings = 2
	middle := draftCaixa("middle", "source", 75)
	middle.Rotation, middle.Facings = 90, 5
	right := draftCaixa("right", "source", 177.5)
	last := draftCaixa("last", "source", 207.7)
	row := []Placement{right, middle, last, left}
	assert.Empty(t, draftLayoutIssue(draftShelfIndex([]FixtureModule{module}), row))
	narrow := module
	narrow.Shelves = []FixtureShelf{{ID: "source", Name: "Base", Thickness: 2, Width: 230, Depth: 80}}
	assert.Contains(t, draftLayoutIssue(draftShelfIndex([]FixtureModule{narrow}), row), "largura")

	// Prateleira superior parcial: o produto alto só cabe fora da projeção dela.
	shelf := FixtureShelf{ID: "source", Name: "Base", Thickness: 2, Width: 152.1, Depth: 80}
	partial := shelf
	partial.ID, partial.X, partial.Width, partial.Elevation = "upper", 40, 112.1, 80
	staggered := draftShelfIndex([]FixtureModule{{
		ID: "module", Name: "Módulo", Width: 152.1, Height: 200, Depth: 80, Shelves: []FixtureShelf{shelf, partial},
	}})
	tall := draftCaixa("left", "source", 0)
	tall.Product.Dimensions.Height = 100
	short := draftCaixa("right", "source", 30.2)
	assert.Empty(t, draftLayoutIssue(staggered, []Placement{tall, short}))
	tall.X, short.X = 30.2, 0
	assert.Contains(t, draftLayoutIssue(staggered, []Placement{tall, short}), "altura")
}

func draftTestModule(id string, x float64, shelves ...FixtureShelf) FixtureModule {
	return FixtureModule{ID: id, Name: "Módulo " + id, X: x, Width: 1000, Height: 1800, Depth: 450, Shelves: shelves}
}

func draftTestShelf(id string, elevation float64) FixtureShelf {
	return FixtureShelf{ID: id, Name: "Prateleira " + id, Elevation: elevation, Width: 1000, Depth: 400, Thickness: 20}
}

func TestDraftGeometryIssue_MensagensDoMotor(t *testing.T) {
	dims := Dimensions{Width: 2000, Height: 1800, Depth: 450}
	valid := []FixtureModule{draftTestModule("m1", 0, draftTestShelf("p1", 300)), draftTestModule("m2", 1000)}
	assert.Empty(t, draftGeometryIssue(dims, valid))
	assert.Empty(t, draftGeometryIssue(dims, nil), "o rascunho aceita a estrutura sem gôndolas")
	assert.Equal(t, "O equipamento deve ter entre 1 e 30 módulos.", geometryError(dims, nil, false))

	assert.Equal(t, "Revise as dimensões do planograma. Use até duas casas decimais.",
		draftGeometryIssue(Dimensions{Width: 2000.001, Height: 1800, Depth: 450}, valid))
	assert.Equal(t, "Os identificadores da geometria devem ser únicos.",
		draftGeometryIssue(dims, []FixtureModule{draftTestModule("m1", 0, draftTestShelf("m1", 300))}))
	assert.Equal(t, "Módulo m2 se sobrepõe a outro módulo.",
		draftGeometryIssue(dims, []FixtureModule{draftTestModule("m1", 0), draftTestModule("m2", 999.99)}))
	assert.Equal(t, "Módulo m2 ultrapassa as dimensões do equipamento.",
		draftGeometryIssue(dims, []FixtureModule{draftTestModule("m2", 1000.01)}))
	assert.Equal(t, "Revise as medidas de Módulo m1. Use até duas casas decimais.",
		draftGeometryIssue(dims, []FixtureModule{draftTestModule("m1", -1)}))
	assert.Equal(t, "Revise o nome do módulo.",
		draftGeometryIssue(dims, []FixtureModule{{ID: "m", Name: "  ", Width: 10, Height: 10, Depth: 10}}))

	high := draftTestShelf("p1", 1790)
	assert.Equal(t, "Prateleira p1 ultrapassa os limites de Módulo m1.",
		draftGeometryIssue(dims, []FixtureModule{draftTestModule("m1", 0, high)}))
	assert.Equal(t, "Prateleira p2 se sobrepõe a outra prateleira em Módulo m1.",
		draftGeometryIssue(dims, []FixtureModule{draftTestModule("m1", 0, draftTestShelf("p1", 300), draftTestShelf("p2", 310))}))
	capacity := 0.001
	heavy := draftTestShelf("p1", 300)
	heavy.CapacityKg = &capacity
	assert.Equal(t, "Revise as medidas ou a capacidade de Prateleira p1 em Módulo m1.",
		draftGeometryIssue(dims, []FixtureModule{draftTestModule("m1", 0, heavy)}))
}

func TestDraftBounds_41GondolasSemTetoDeLargura(t *testing.T) {
	model := DefaultModules("horizonte-planograma-edicao", defaultDraftDimensions, 5)[0]
	modules := make([]FixtureModule, 41)
	for i := range modules {
		modules[i] = model
		modules[i].ID = fmt.Sprintf("module-%d", i)
		modules[i].X = float64(i) * model.Width
		modules[i].Shelves = make([]FixtureShelf, len(model.Shelves))
		for j, shelf := range model.Shelves {
			shelf.ID = fmt.Sprintf("%s-%d", shelf.ID, i)
			modules[i].Shelves[j] = shelf
		}
	}
	bounds := draftBounds(modules)
	assert.Equal(t, Dimensions{Width: 53300, Height: 1800, Depth: 450}, bounds)
	assert.Empty(t, draftGeometryIssue(bounds, modules))
	assert.Contains(t, geometryError(bounds, modules, false), "entre 1 e 30 módulos")
	assert.Equal(t, defaultDraftDimensions, draftBounds(nil))
}

func TestDraftRound_IgualAoMathRound(t *testing.T) {
	for input, want := range map[float64]float64{2.5: 3, -2.5: -2, -0.5: 0, 0.49999999999999994: 0} {
		assert.Equal(t, want, geometryRound(input), "Math.round(%v)", input)
	}
	assert.True(t, math.IsNaN(geometryRound(math.NaN())))
	// Em float64, 1.005 * 100 = 100.49999999999999 e 30.29 * 100 = 3028.9999999999995,
	// como no JavaScript (constantes Go seriam exatas; aqui a conta é em tempo de execução).
	for mm, want := range map[float64]float64{1.005: 100, 30.29: 3029, 30.2: 3020, 0.1: 10} {
		assert.Equal(t, want, geometryTicks(mm), "ticks(%v)", mm)
	}
}

func TestDraftText_TrimELengthDoJavaScript(t *testing.T) {
	assert.Equal(t, "Prateleira", jsTrim("\uFEFF\u00A0 Prateleira\t\n"))
	assert.Equal(t, "\u0085x", jsTrim("\u0085x"), "U+0085 não é espaço no JavaScript")
	assert.Equal(t, 1, textLength("😀"), "o zod 4 conta code points")
	assert.Equal(t, 5, textLength("Cafés"))
}

func TestPlanningJSNumber_ComoNumberDoJavaScript(t *testing.T) {
	cases := map[string]float64{"": 0, " 2 ": 2, "2.0": 2, "1e1": 10, "0x10": 16, "0b11": 3, "0o17": 15, "012": 12, ".5": 0.5}
	for input, want := range cases {
		assert.Equal(t, want, planningJSNumber(input), "Number(%q)", input)
	}
	for _, input := range []string{"abc", "2a", "-0x10", "1_000", "0x", "NaN", "inf"} {
		assert.True(t, math.IsNaN(planningJSNumber(input)), "Number(%q)", input)
	}
	assert.True(t, math.IsInf(planningJSNumber("Infinity"), 1))
}

func planDecodeBody[T any](t *testing.T, body string) T {
	t.Helper()
	var out T
	require.NoError(t, json.Unmarshal([]byte(body), &out))
	return out
}

func TestDraftCreateBody_UniaoDoSchema(t *testing.T) {
	parse := func(body string) (draftCreate, bool) {
		b := planDecodeBody[draftCreateBody](t, body)
		return b.parse()
	}
	blank, ok := parse(`{"name":"  Modelo vazio ","storeId":"s1","category":" Cafés ","origin":{"kind":"blank","x":1}}`)
	require.True(t, ok)
	assert.Equal(t, "Modelo vazio", blank.Name)
	assert.Equal(t, "Cafés", blank.Category)
	assert.True(t, blank.Blank)
	assert.Nil(t, blank.ProjectID)

	copied, ok := parse(`{"name":"Cópia","storeId":"s1","projectId":"p1","category":"Cafés","origin":{"kind":"copy","storeId":"s2","planogramId":"pl","revision":3.0}}`)
	require.True(t, ok)
	assert.Equal(t, &DraftSource{Kind: "copy", StoreID: "s2", PlanogramID: "pl", Revision: 3}, copied.Source)
	assert.Equal(t, "p1", *copied.ProjectID)

	legacy, ok := parse(`{"name":"Alocação","storeId":"s1","assignmentId":"s1-eq-1"}`)
	require.True(t, ok)
	assert.Equal(t, "s1-eq-1", legacy.AssignmentID)

	for _, body := range []string{
		`{"name":"x","storeId":"s1","assignmentId":"a","category":"Cafés"}`,
		`{"name":"x","storeId":"s1","assignmentId":"a","origin":{"kind":"blank"}}`,
		`{"name":"x","storeId":"s1","category":"Cafés","origin":{"kind":"blank"},"assignmentId":null}`,
		`{"name":"x","storeId":"s1","category":"Cafés","origin":{"kind":"blank"},"projectId":null}`,
		`{"name":"x","storeId":"s1","category":"Cafés","origin":{"kind":"copy","storeId":"s2","planogramId":"p","revision":0}}`,
		`{"name":"x","storeId":"s1","category":"Cafés","origin":{"kind":"other"}}`,
		`{"name":"x","storeId":"s1","category":"Cafés","origin":null}`,
		`{"name":"x","storeId":"s1","category":"Cafés"}`,
		`{"name":"   ","storeId":"s1","category":"Cafés","origin":{"kind":"blank"}}`,
		`{"name":"x","storeId":"","category":"Cafés","origin":{"kind":"blank"}}`,
		`{"name":"x","storeId":"s1"}`,
	} {
		_, ok := parse(body)
		assert.False(t, ok, body)
	}
}

func TestDraftWriteBody_CamposDoSchema(t *testing.T) {
	const shelf = `{"id":"p1","name":" Prateleira 1 ","x":0,"elevation":300,"width":1000,"depth":400,"thickness":20,"capacityKg":null}`
	const placement = `{"id":"e1","productId":"pr","shelfId":"p1","x":0,"rotation":90,"facings":2.0,"rows":1,"stacks":1}`
	parse := func(body string) (draftWrite, bool) {
		b := planDecodeBody[draftWriteBody](t, body)
		return b.parse()
	}
	write, ok := parse(`{"revision":2,"placements":[` + placement + `],"geometry":{"dimensions":{"width":1000,"height":1800,"depth":450},
		"modules":[{"id":"m1","name":"Módulo 1","x":0,"width":1000,"height":1800,"depth":450,"shelves":[` + shelf + `]}]}}`)
	require.True(t, ok)
	assert.Equal(t, 2, write.Revision)
	require.NotNil(t, write.Geometry)
	assert.Equal(t, "Prateleira 1", write.Geometry.Modules[0].Shelves[0].Name, "nomes chegam aparados")
	assert.Nil(t, write.Geometry.Modules[0].Shelves[0].CapacityKg)
	assert.Equal(t, 90, write.Placements[0].Rotation)
	assert.Equal(t, 2, write.Placements[0].Facings)

	withoutGeometry, ok := parse(`{"revision":1,"placements":[]}`)
	require.True(t, ok)
	assert.Nil(t, withoutGeometry.Geometry)

	for _, body := range []string{
		`{"revision":1}`,
		`{"revision":0,"placements":[]}`,
		`{"revision":1.5,"placements":[]}`,
		`{"revision":1,"placements":[],"geometry":null}`,
		`{"revision":1,"placements":[{"id":"e1","productId":"pr","shelfId":"p1","x":-1,"rotation":0,"facings":1,"rows":1,"stacks":1}]}`,
		`{"revision":1,"placements":[{"id":"e1","productId":"pr","shelfId":"p1","x":0,"rotation":45,"facings":1,"rows":1,"stacks":1}]}`,
		`{"revision":1,"placements":[{"id":"e1","productId":"pr","shelfId":"p1","x":0,"rotation":0,"facings":1.5,"rows":1,"stacks":1}]}`,
		`{"revision":1,"placements":[{"id":"e1","productId":"pr","shelfId":"p1","x":0,"rotation":0,"facings":101,"rows":1,"stacks":1}]}`,
		`{"revision":1,"placements":[{"id":"e1","productId":"pr","shelfId":"p1","x":30001,"rotation":0,"facings":1,"rows":1,"stacks":1}]}`,
		`{"revision":1,"placements":[{"id":"e1","productId":"pr","shelfId":"p1","x":0,"rotation":0,"facings":1,"rows":1,"stacks":1,"copiedFrom":null}]}`,
		`{"revision":1,"placements":[null]}`,
		`{"revision":1,"placements":[],"geometry":{"dimensions":{"width":1,"height":1,"depth":1},"modules":[{"id":"m","name":"M","x":0,"width":1,"height":1,"depth":1,"shelves":[{"id":"p","name":"P","x":0,"elevation":0,"width":1,"depth":1,"thickness":1}]}]}}`,
		`{"revision":1,"placements":[],"geometry":{"dimensions":{"width":1,"height":1},"modules":[]}}`,
	} {
		_, ok := parse(body)
		assert.False(t, ok, body)
	}
}

func TestProjectBody_CamposDoSchema(t *testing.T) {
	const valid = `{"name":" Projeto ","description":" ","objective":"","category":"Cafés","storeIds":["s1","s1"],
		"clusterIds":[],"owners":["Mariana Costa"],"priority":"high","status":"planned","startDate":"2028-02-29","dueDate":""`
	parse := func(body string, update bool) (projectFields, bool) {
		b := planDecodeBody[projectBody](t, body)
		return b.parse(update)
	}
	fields, ok := parse(valid+`}`, false)
	require.True(t, ok)
	assert.Equal(t, "Projeto", fields.Name)
	assert.Equal(t, "", fields.Description)
	assert.Equal(t, []string{"s1"}, planningUnique(fields.StoreIDs))
	_, ok = parse(valid+`}`, true)
	assert.False(t, ok, "a edição exige a revisão")
	fields, ok = parse(valid+`,"revision":2}`, true)
	require.True(t, ok)
	assert.Equal(t, 2, fields.Revision)

	for _, body := range []string{
		`{"name":"P","description":"","objective":"","category":"C","storeIds":[],"clusterIds":[],"owners":["M"],"priority":"low","status":"planned","startDate":"","dueDate":""}`,
		`{"name":"P","description":"","objective":"","category":"C","storeIds":["s"],"clusterIds":[],"owners":[],"priority":"low","status":"planned","startDate":"","dueDate":""}`,
		`{"name":"P","description":"","objective":"","category":"C","storeIds":["s"],"clusterIds":[],"owners":["M"],"priority":"urgent","status":"planned","startDate":"","dueDate":""}`,
		`{"name":"P","description":"","objective":"","category":"C","storeIds":["s"],"clusterIds":[],"owners":["M"],"priority":"low","status":"planned","startDate":"2026-02-30","dueDate":""}`,
		`{"name":"P","description":"","objective":"","category":"C","storeIds":["s"],"clusterIds":[],"owners":["M"],"priority":"low","status":"planned","startDate":"2026-1-05","dueDate":""}`,
		`{"name":"P","description":"","objective":"","category":"C","storeIds":["s"],"clusterIds":[""],"owners":["M"],"priority":"low","status":"planned","startDate":"","dueDate":""}`,
		`{"name":"P","description":"","objective":"","category":"C","storeIds":["s"],"clusterIds":[],"owners":["M"],"priority":"low","status":"planned","startDate":""}`,
	} {
		_, ok := parse(body, false)
		assert.False(t, ok, body)
	}
}
