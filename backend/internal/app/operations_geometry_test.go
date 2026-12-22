package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Porte de src/engine/fixture-geometry.ts. Os valores esperados vêm do motor em
// TypeScript (node) para as mesmas entradas.

func TestGeometryRound_IgualAoMathRound(t *testing.T) {
	cases := map[float64]float64{
		2.5: 3, -2.5: -2, 1.5: 2, -0.5: 0, 0.5: 1,
		// floor(x + 0.5) daria 1: o V8 devolve 0.
		0.49999999999999994: 0,
		4503599627370495.5:  4503599627370496,
	}
	for value, want := range cases {
		assert.Equal(t, want, geometryRound(value), "Math.round(%v)", value)
	}
}

func TestGeometryTicks_AritmeticaDoMotor(t *testing.T) {
	// 1.005 * 100 = 100.49999999999999 em double: ticks 100, e a medida não tem
	// duas casas exatas.
	assert.Equal(t, 100.0, geometryTicks(1.005))
	assert.False(t, geometryMeasurement(1.005, 0.01, 30000))
	// 0.1 + 0.2 tem erro de representação, mas está na grade de 0,01 mm.
	assert.Equal(t, 30.0, geometryTicks(0.1+0.2))
	assert.True(t, geometryMeasurement(0.1+0.2, 0.01, 30000))
	// limitTicks arredonda para baixo, com folga de 1e-7.
	assert.Equal(t, 100055.0, geometryLimitTicks(1000.555))
	assert.Equal(t, 30.0, geometryLimitTicks(0.1+0.2))
	assert.False(t, geometryMeasurement(30000.01, 0, 30000))
	assert.False(t, geometryMeasurement(-0.01, 0, 30000))
	assert.True(t, geometryMeasurement(0, 0, 30000))
	assert.False(t, geometryMeasurement(0, 0.01, 30000))
	// Faixas que se tocam não se sobrepõem.
	assert.False(t, geometryIntersects(0, 600, 600, 10))
	assert.True(t, geometryIntersects(0, 600, 599.99, 10))
}

// opsTestModules é a geometria de dois módulos usada nos casos abaixo.
func opsTestModules() []FixtureModule {
	capacity := 35.0
	return []FixtureModule{
		{ID: "m1", Name: "Módulo 1", X: 0, Width: 600, Height: 1650, Depth: 480, Shelves: []FixtureShelf{
			{ID: "s1", Name: "Prateleira 1", Elevation: 300, Width: 600, Depth: 480, Thickness: 25},
			{ID: "s2", Name: "Prateleira 2", Elevation: 600, Width: 600, Depth: 480, Thickness: 25, CapacityKg: &capacity},
		}},
		{ID: "m2", Name: "Módulo 2", X: 625, Width: 600, Height: 1650, Depth: 480, Shelves: []FixtureShelf{}},
	}
}

func TestGeometryError_MensagensDoMotor(t *testing.T) {
	dims := Dimensions{Width: 1250, Height: 1650, Depth: 480}
	assert.Empty(t, geometryError(dims, opsTestModules(), false))

	cases := []struct {
		name   string
		change func(m []FixtureModule) []FixtureModule
		want   string
	}{
		{"sem módulos", func([]FixtureModule) []FixtureModule { return nil }, "O equipamento deve ter entre 1 e 30 módulos."},
		{"id repetido entre módulo e prateleira", func(m []FixtureModule) []FixtureModule { m[1].ID = "s1"; return m }, "Os identificadores da geometria devem ser únicos."},
		{"id vazio", func(m []FixtureModule) []FixtureModule { m[0].Shelves[1].ID = ""; return m }, "Os identificadores da geometria devem ser únicos."},
		{"nome em branco", func(m []FixtureModule) []FixtureModule { m[0].Name = " \u00a0"; return m }, "Revise o nome do módulo."},
		{"nome com 81 caracteres", func(m []FixtureModule) []FixtureModule { m[0].Shelves[0].Name = strings.Repeat("a", 81); return m }, "Revise o nome da prateleira."},
		{"três casas decimais", func(m []FixtureModule) []FixtureModule { m[1].Width = 600.005; return m }, "Revise as medidas de Módulo 2. Use até duas casas decimais."},
		{"capacidade zero", func(m []FixtureModule) []FixtureModule { zero := 0.0; m[0].Shelves[0].CapacityKg = &zero; return m }, "Revise as medidas ou a capacidade de Prateleira 1 em Módulo 1."},
		{"módulo além da largura", func(m []FixtureModule) []FixtureModule { m[1].X = 650.01; return m }, "Módulo 2 ultrapassa as dimensões do equipamento."},
		{"módulo mais alto", func(m []FixtureModule) []FixtureModule { m[0].Height = 1650.01; return m }, "Módulo 1 ultrapassa as dimensões do equipamento."},
		{"módulos sobrepostos", func(m []FixtureModule) []FixtureModule { m[1].X = 590; return m }, "Módulo 2 se sobrepõe a outro módulo."},
		{"prateleira mais larga", func(m []FixtureModule) []FixtureModule { m[0].Shelves[0].X = 0.01; return m }, "Prateleira 1 ultrapassa os limites de Módulo 1."},
		{"prateleiras sobrepostas", func(m []FixtureModule) []FixtureModule { m[0].Shelves[1].Elevation = 324.99; return m }, "Prateleira 2 se sobrepõe a outra prateleira em Módulo 1."},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, geometryError(dims, c.change(opsTestModules()), false), c.name)
	}

	// Módulos fora de ordem são conferidos pela posição horizontal.
	reordered := opsTestModules()
	reordered[0], reordered[1] = reordered[1], reordered[0]
	assert.Empty(t, geometryError(dims, reordered, false))
	// Prateleiras que se tocam são válidas.
	touching := opsTestModules()
	touching[0].Shelves[1].Elevation = 325
	assert.Empty(t, geometryError(dims, touching, false))
}

func TestGeometryError_LimitesDeQuantidadeERascunho(t *testing.T) {
	many := make([]FixtureModule, 31)
	for i := range many {
		many[i] = FixtureModule{ID: string(rune('a' + i)), Name: "M", X: float64(i * 10), Width: 10, Height: 100, Depth: 10, Shelves: []FixtureShelf{}}
	}
	dims := Dimensions{Width: 400, Height: 100, Depth: 10}
	assert.Equal(t, "O equipamento deve ter entre 1 e 30 módulos.", geometryError(dims, many, false))
	assert.Empty(t, geometryError(dims, many, true), "o rascunho não limita a quantidade")
	assert.Empty(t, geometryError(dims, nil, true))

	modules := DefaultModules("eq", Dimensions{Width: 1000, Height: 2100, Depth: 520}, 201)
	assert.Equal(t, 201, shelfCount(modules))
	assert.Equal(t, "O equipamento aceita até 200 prateleiras.", geometryError(Dimensions{Width: 1000, Height: 2100, Depth: 520}, modules, false))

	far := opsTestModules()
	far[1].X = 40000
	wide := Dimensions{Width: 50000, Height: 1650, Depth: 480}
	assert.Equal(t, "Revise as medidas de Módulo 2. Use até duas casas decimais.", geometryError(wide, far, false))
	assert.Equal(t, "Módulo 2 ultrapassa as dimensões do equipamento.", geometryError(Dimensions{Width: 30000, Height: 1650, Depth: 480}, far, true),
		"no rascunho x passa de 30000 mm e esbarra só no contorno")
}

func TestGeometryError_ModulosPadraoSaoValidos(t *testing.T) {
	for _, f := range demoFixtures {
		modules := DefaultModules("eq", f.dims, f.shelves)
		assert.Empty(t, geometryError(f.dims, modules, false), f.name)
		assert.Equal(t, f.shelves, shelfCount(modules))
	}
}

func TestFixtureGeometry_RevisaoEModulosPadrao(t *testing.T) {
	updated := time.Date(2026, 12, 21, 10, 30, 0, 123456000, time.FixedZone("BRT", -3*3600))
	row := fixtureRow{ID: "eq", Width: 1000, Height: 2100, Depth: 520, ShelfCount: 6, UpdatedAt: updated}

	geometry := fixtureGeometry(row)
	data, err := json.Marshal(row.fixture())
	require.NoError(t, err)
	var fixture struct {
		UpdatedAt string `json:"updatedAt"`
	}
	require.NoError(t, json.Unmarshal(data, &fixture))
	assert.Equal(t, fixture.UpdatedAt, geometry.Revision, "sem geometria, a revisão é o updatedAt do JSON")
	assert.False(t, geometry.Configured)
	require.Len(t, geometry.Modules, 1)
	assert.Len(t, geometry.Modules[0].Shelves, 6)

	revision := "rev-1"
	row.GeometryRevision = &revision
	row.Modules = NewJSON(opsTestModules())
	geometry = fixtureGeometry(row)
	assert.Equal(t, "rev-1", geometry.Revision)
	assert.True(t, geometry.Configured)
	assert.Len(t, geometry.Modules, 2)
}

func TestGeometryFields_SchemaDaGravacao(t *testing.T) {
	parse := func(body string) ([]FixtureModule, bool) {
		var fields geometryFields
		require.NoError(t, json.Unmarshal([]byte(body), &fields))
		return fields.modules()
	}
	shelf := `{"id":"s1","name":" Prateleira 1 ","x":0,"elevation":300,"width":600,"depth":480,"thickness":25,"capacityKg":null,"extra":1}`
	modules, ok := parse(`{"revision":"r","modules":[{"id":"m1","name":" Módulo 1 ","x":0,"width":600,"height":1650,"depth":480,"shelves":[` + shelf + `]}]}`)
	require.True(t, ok)
	assert.Equal(t, "Módulo 1", modules[0].Name, "nomes chegam aparados, como no zod")
	assert.Equal(t, "Prateleira 1", modules[0].Shelves[0].Name)
	assert.Nil(t, modules[0].Shelves[0].CapacityKg)

	for name, body := range map[string]string{
		"sem revisão":           `{"modules":[{"id":"m1","name":"M","x":0,"width":1,"height":1,"depth":1,"shelves":[]}]}`,
		"revisão vazia":         `{"revision":"","modules":[{"id":"m1","name":"M","x":0,"width":1,"height":1,"depth":1,"shelves":[]}]}`,
		"sem módulos":           `{"revision":"r","modules":[]}`,
		"sem x":                 `{"revision":"r","modules":[{"id":"m1","name":"M","width":1,"height":1,"depth":1,"shelves":[]}]}`,
		"sem prateleiras":       `{"revision":"r","modules":[{"id":"m1","name":"M","x":0,"width":1,"height":1,"depth":1}]}`,
		"nome em branco":        `{"revision":"r","modules":[{"id":"m1","name":"  ","x":0,"width":1,"height":1,"depth":1,"shelves":[]}]}`,
		"id com 151 caracteres": `{"revision":"r","modules":[{"id":"` + strings.Repeat("i", 151) + `","name":"M","x":0,"width":1,"height":1,"depth":1,"shelves":[]}]}`,
		"capacidade ausente":    `{"revision":"r","modules":[{"id":"m1","name":"M","x":0,"width":1,"height":1,"depth":1,"shelves":[{"id":"s1","name":"P","x":0,"elevation":0,"width":1,"depth":1,"thickness":1}]}]}`,
		"módulo nulo":           `{"revision":"r","modules":[null]}`,
	} {
		_, ok := parse(body)
		assert.False(t, ok, name)
	}
}

func TestValidacao_TextoGTINEInteiros(t *testing.T) {
	assert.Equal(t, "abc", jsTrim("\u00a0\ufeff abc \u3000"))
	assert.Equal(t, "\u0085abc", jsTrim("\u0085abc"), "NEL não é espaço para o JavaScript")
	assert.Equal(t, 2, jsLength("😀"), "String.length conta unidades UTF-16 (motor)")
	assert.Equal(t, 1, textLength("😀"), "o zod 4 conta code points")
	assert.Equal(t, 5, jsLength("Cafés"))

	value := "  Lager  "
	assert.True(t, opsText(&value, 1, 5))
	assert.Equal(t, "Lager", value)
	blank := "   "
	assert.False(t, opsText(&blank, 1, 120))
	assert.False(t, opsText(nil, 0, 120))

	for _, code := range []string{"2000000001012", "96385074", "036000291452", "10012345678902"} {
		assert.True(t, validGTIN(code), code)
	}
	for _, code := range []string{"2000000001013", "", "1234567", "123456789", "20000000010１2", " 2000000001012"} {
		assert.False(t, validGTIN(code), code)
	}

	assert.True(t, opsSafeInt(200))
	assert.False(t, opsSafeInt(2.5))
	assert.False(t, opsSafeInt(1<<53), "zod 4 aceita só inteiros seguros")
	one, zero := 1.0, 0.0
	assert.True(t, opsRevision(&one))
	assert.False(t, opsRevision(&zero))
	assert.False(t, opsRevision(nil))
}
