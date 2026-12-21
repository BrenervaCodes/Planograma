package app

import (
	"cmp"
	"fmt"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"
)

// Geometria dos modelos de equipamento (docs/FIXTURE_GEOMETRY.md). A validação é
// porta fiel de src/engine/fixture-geometry.ts; leitura e gravação seguem
// src/mocks/fixture-handlers.ts.
//
// As medidas são milímetros com até duas casas. As comparações usam "ticks" de
// 0,01 mm calculados com a mesma aritmética de ponto flutuante do JavaScript:
// mesmo arredondamento de Math.round e conversões explícitas para float64, que
// impedem o compilador de fundir multiplicação e soma (FMA) e mudar o último bit.

const (
	geometryMaxModules = 30
	geometryMaxShelves = 200
	// geometryMaxLayoutWidth é Number.MAX_SAFE_INTEGER / 100, o limite de
	// posição horizontal dos rascunhos de planograma.
	geometryMaxLayoutWidth = float64(1<<53-1) / 100
)

// geometryRound é Math.round: o inteiro mais próximo, com empate para +∞. Mesma
// construção do V8 (teto e correção), exata para qualquer double, inclusive
// 0.49999999999999994, que floor(x + 0.5) arredondaria para 1.
func geometryRound(x float64) float64 {
	r := math.Ceil(x)
	if r-0.5 > x {
		r--
	}
	return r
}

// geometryTicks é ticks(): milímetros em centésimos, com Math.round.
func geometryTicks(mm float64) float64 { return geometryRound(float64(mm * 100)) }

// geometryLimitTicks é limitTicks(): o contorno externo, arredondado para baixo
// com folga de 1e-7 para absorver o erro da multiplicação.
func geometryLimitTicks(mm float64) float64 { return math.Floor(float64(mm*100) + 1e-7) }

// geometryMeasurement é measurement(): valor finito no intervalo e com até duas
// casas decimais.
func geometryMeasurement(value, minimum, maximum float64) bool {
	return !math.IsInf(value, 0) && !math.IsNaN(value) && value >= minimum && value <= maximum &&
		math.Abs(value-geometryTicks(value)/100) < 1e-9
}

// geometryIntersects é intersects(): faixas que apenas se tocam não colidem.
func geometryIntersects(start, size, other, otherSize float64) bool {
	return geometryTicks(start) < geometryTicks(other)+geometryTicks(otherSize) &&
		geometryTicks(other) < geometryTicks(start)+geometryTicks(size)
}

// shelfCount é o total de prateleiras dos módulos.
func shelfCount(modules []FixtureModule) int {
	total := 0
	for _, module := range modules {
		total += len(module.Shelves)
	}
	return total
}

// geometryError é geometryError() do motor: devolve a primeira mensagem de
// erro, ou "" quando a geometria cabe nas dimensões. draft relaxa os limites
// de quantidade e de posição horizontal (rascunhos de planograma, ver
// draftGeometryError no motor).
func geometryError(dims Dimensions, modules []FixtureModule, draft bool) string {
	if !draft && (len(modules) < 1 || len(modules) > geometryMaxModules) {
		return fmt.Sprintf("O equipamento deve ter entre 1 e %d módulos.", geometryMaxModules)
	}
	if !draft && shelfCount(modules) > geometryMaxShelves {
		return fmt.Sprintf("O equipamento aceita até %d prateleiras.", geometryMaxShelves)
	}
	maxX := 30000.0
	if draft {
		maxX = geometryMaxLayoutWidth
	}

	ids := make(map[string]bool)
	previousEnd := 0.0
	// [...modules].sort((a, b) => a.x - b.x): ordenação estável.
	ordered := slices.Clone(modules)
	slices.SortStableFunc(ordered, func(a, b FixtureModule) int { return cmp.Compare(a.X, b.X) })
	for _, module := range ordered {
		if module.ID == "" || ids[module.ID] {
			return "Os identificadores da geometria devem ser únicos."
		}
		ids[module.ID] = true
		if name := opsTrim(module.Name); name == "" || opsLength(name) > 80 {
			return "Revise o nome do módulo."
		}
		if !geometryMeasurement(module.X, 0, maxX) || !geometryMeasurement(module.Width, 0.01, 30000) ||
			!geometryMeasurement(module.Height, 0.01, 30000) || !geometryMeasurement(module.Depth, 0.01, 30000) {
			return fmt.Sprintf("Revise as medidas de %s. Use até duas casas decimais.", module.Name)
		}
		x, width := geometryTicks(module.X), geometryTicks(module.Width)
		if x+width > geometryLimitTicks(dims.Width) ||
			geometryTicks(module.Height) > geometryLimitTicks(dims.Height) ||
			geometryTicks(module.Depth) > geometryLimitTicks(dims.Depth) {
			return module.Name + " ultrapassa as dimensões do equipamento."
		}
		if x < previousEnd {
			return module.Name + " se sobrepõe a outro módulo."
		}
		previousEnd = x + width

		for index, shelf := range module.Shelves {
			if shelf.ID == "" || ids[shelf.ID] {
				return "Os identificadores da geometria devem ser únicos."
			}
			ids[shelf.ID] = true
			if name := opsTrim(shelf.Name); name == "" || opsLength(name) > 80 {
				return "Revise o nome da prateleira."
			}
			if !geometryMeasurement(shelf.X, 0, 30000) || !geometryMeasurement(shelf.Elevation, 0, 30000) ||
				!geometryMeasurement(shelf.Width, 0.01, 30000) || !geometryMeasurement(shelf.Depth, 0.01, 30000) ||
				!geometryMeasurement(shelf.Thickness, 0.01, 30000) ||
				(shelf.CapacityKg != nil && !geometryMeasurement(*shelf.CapacityKg, 0.01, 30000)) {
				return fmt.Sprintf("Revise as medidas ou a capacidade de %s em %s.", shelf.Name, module.Name)
			}
			if geometryTicks(shelf.X)+geometryTicks(shelf.Width) > geometryTicks(module.Width) ||
				geometryTicks(shelf.Elevation)+geometryTicks(shelf.Thickness) > geometryTicks(module.Height) ||
				geometryTicks(shelf.Depth) > geometryTicks(module.Depth) {
				return fmt.Sprintf("%s ultrapassa os limites de %s.", shelf.Name, module.Name)
			}
			for _, other := range module.Shelves[:index] {
				if geometryIntersects(shelf.X, shelf.Width, other.X, other.Width) &&
					geometryIntersects(shelf.Elevation, shelf.Thickness, other.Elevation, other.Thickness) {
					return fmt.Sprintf("%s se sobrepõe a outra prateleira em %s.", shelf.Name, module.Name)
				}
			}
		}
	}
	return ""
}

// ---------------------------------------------------------------- leitura e gravação

// FixtureGeometry é o tipo do contrato (src/contracts/fixture-geometry.ts).
type FixtureGeometry struct {
	Revision   string          `json:"revision"`
	Dimensions Dimensions      `json:"dimensions"`
	Configured bool            `json:"configured"`
	Modules    []FixtureModule `json:"modules"`
}

// opsJSONTime é a string que o JSON de um time.Time produz (sem as aspas).
func opsJSONTime(t time.Time) string {
	data, err := t.MarshalJSON()
	if err != nil || len(data) < 2 {
		return t.Format(time.RFC3339Nano)
	}
	return string(data[1 : len(data)-1])
}

// geometryRevision é a revisão da geometria: a gravada ou, enquanto o modelo
// nunca foi editado, o updatedAt do modelo, exatamente como aparece no JSON do
// Fixture, para o cliente poder devolvê-la.
func geometryRevision(row fixtureRow) string {
	if row.GeometryRevision != nil {
		return *row.GeometryRevision
	}
	return opsJSONTime(row.UpdatedAt)
}

// fixtureGeometry é fixtureGeometry() de fixture-handlers.ts: sem módulos
// gravados, devolve os módulos padrão do motor com configured false.
func fixtureGeometry(row fixtureRow) FixtureGeometry {
	dims := Dimensions{Width: row.Width, Height: row.Height, Depth: row.Depth}
	modules := row.Modules.V
	if modules == nil {
		modules = DefaultModules(row.ID, dims, row.ShelfCount)
	}
	return FixtureGeometry{
		Revision: geometryRevision(row), Dimensions: dims, Configured: row.Modules.V != nil, Modules: modules,
	}
}

func (a *API) getFixtureGeometry(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	row, err := findFixture(a.db.WithContext(ctx), scopeFrom(ctx).CompanyID, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, fixtureGeometry(row))
}

// geometryFields reproduz geometryWrite de fixture-handlers.ts com
// moduleListSchema (fixture-geometry-validation.ts).
type geometryFields struct {
	Revision *string                `json:"revision"`
	Modules  []geometryModuleFields `json:"modules"`
}

type geometryModuleFields struct {
	ID      *string               `json:"id"`
	Name    *string               `json:"name"`
	X       *float64              `json:"x"`
	Width   *float64              `json:"width"`
	Height  *float64              `json:"height"`
	Depth   *float64              `json:"depth"`
	Shelves []geometryShelfFields `json:"shelves"`
}

type geometryShelfFields struct {
	ID         *string            `json:"id"`
	Name       *string            `json:"name"`
	X          *float64           `json:"x"`
	Elevation  *float64           `json:"elevation"`
	Width      *float64           `json:"width"`
	Depth      *float64           `json:"depth"`
	Thickness  *float64           `json:"thickness"`
	CapacityKg Optional[*float64] `json:"capacityKg"`
}

// modules valida o corpo e devolve os módulos como o zod os entrega: nomes
// aparados e apenas as chaves do contrato. ok é false quando o corpo não segue
// o schema.
func (f *geometryFields) modules() (modules []FixtureModule, ok bool) {
	if f.Revision == nil || *f.Revision == "" || len(f.Modules) < 1 || len(f.Modules) > geometryMaxModules {
		return nil, false
	}
	elementID := func(id *string) bool { return id != nil && *id != "" && opsLength(*id) <= 150 }
	present := func(values ...*float64) bool { return !slices.Contains(values, nil) }
	modules = make([]FixtureModule, len(f.Modules))
	for i, m := range f.Modules {
		if !elementID(m.ID) || !opsText(m.Name, 1, 80) || !present(m.X, m.Width, m.Height, m.Depth) ||
			m.Shelves == nil || len(m.Shelves) > geometryMaxShelves {
			return nil, false
		}
		shelves := make([]FixtureShelf, len(m.Shelves))
		for j, s := range m.Shelves {
			if !elementID(s.ID) || !opsText(s.Name, 1, 80) || !present(s.X, s.Elevation, s.Width, s.Depth, s.Thickness) ||
				!s.CapacityKg.Set {
				return nil, false
			}
			shelves[j] = FixtureShelf{
				ID: *s.ID, Name: *s.Name, X: *s.X, Elevation: *s.Elevation, Width: *s.Width, Depth: *s.Depth,
				Thickness: *s.Thickness, CapacityKg: s.CapacityKg.Value,
			}
		}
		modules[i] = FixtureModule{
			ID: *m.ID, Name: *m.Name, X: *m.X, Width: *m.Width, Height: *m.Height, Depth: *m.Depth, Shelves: shelves,
		}
	}
	return modules, true
}

// saveFixtureGeometry é saveGeometry() de fixture-handlers.ts. Ordem do mock:
// modelo (404), corpo (422), revisão (409) e geometria contra as dimensões
// externas (422 com a mensagem do motor). A gravação torna a geometria
// explícita, troca a revisão e recalcula shelfCount do modelo.
func (a *API) saveFixtureGeometry(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	id := chi.URLParam(r, "id")
	// O mock lê o corpo primeiro, mas só o valida depois de achar o modelo.
	var body geometryFields
	decodeErr := decode(r, &body)

	var saved fixtureRow
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current fixtureRow
		found, err := opsLockByID(tx, &current, scope.CompanyID, id)
		if err != nil {
			return internal("buscar equipamento", err)
		}
		if !found {
			return errFixtureNotFound()
		}
		if decodeErr != nil {
			return invalidBody(decodeErr, "INVALID_FIXTURE_GEOMETRY", "Revise os campos da geometria.")
		}
		modules, ok := body.modules()
		if !ok {
			return errInvalid("INVALID_FIXTURE_GEOMETRY", "Revise os campos da geometria.")
		}
		if *body.Revision != geometryRevision(current) {
			return errConflict("STALE_FIXTURE_GEOMETRY", "O equipamento foi alterado. Reabra a geometria para obter a versão atual.")
		}
		dims := Dimensions{Width: current.Width, Height: current.Height, Depth: current.Depth}
		if message := geometryError(dims, modules, false); message != "" {
			return errInvalid("INVALID_FIXTURE_GEOMETRY", message)
		}
		if err := tx.Model(&fixtureRow{}).Where("id = ?", id).Updates(map[string]any{
			"modules": NewJSON(modules), "geometry_revision": newID(), "shelf_count": shelfCount(modules),
			"updated_at": a.now(),
		}).Error; err != nil {
			return internal("gravar geometria", err)
		}
		if err := tx.Where("id = ?", id).Take(&saved).Error; err != nil {
			return internal("reler equipamento", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, fixtureGeometry(saved))
}
