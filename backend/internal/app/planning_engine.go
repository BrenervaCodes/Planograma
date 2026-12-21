package app

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"
)

// Porte do motor do editor usado pelo servidor para validar rascunhos:
// geometryError, draftGeometryError e draftBounds (src/engine/fixture-geometry.ts),
// shelfIndex e layoutIssue (src/engine/planogram.ts). A aritmética é a mesma do
// JavaScript: medidas em milímetros com até duas casas, comparadas em centésimos
// de milímetro ("ticks"), tudo em float64. As mensagens são as do motor, porque a
// interface as exibe como vêm da API.
//
// Os nomes levam o prefixo draft/planogram para não colidir com portes parciais
// do mesmo motor em outros módulos do pacote.

const (
	// maxDraftPlacements e maxDraftPlacementCount são maxPlacements e
	// maxPlacementCount de src/contracts/planning.ts.
	maxDraftPlacements     = 500
	maxDraftPlacementCount = 100
	// maxFixtureModules e maxFixtureShelves valem para o modelo de equipamento;
	// o rascunho não tem esses limites.
	maxFixtureModules = 30
	maxFixtureShelves = 200
	// maxDraftMeasurement é o teto padrão de measurement() (mm).
	maxDraftMeasurement = 30000
)

// maxDraftLayoutWidth é Number.MAX_SAFE_INTEGER / 100: o rascunho cresce com as
// gôndolas, sem o teto de 30 m do modelo de equipamento.
var maxDraftLayoutWidth = float64(1<<53-1) / 100

// defaultDraftDimensions é a área do modelo vazio (defaultDraftDimensions).
var defaultDraftDimensions = Dimensions{Width: 1300, Height: 1800, Depth: 450}

// draftRound é Math.round: o empate arredonda para +∞ (math.Round afasta do zero).
func draftRound(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	r := math.Floor(x)
	if x-r >= 0.5 {
		r++
	}
	return r
}

func draftTicks(mm float64) float64      { return draftRound(mm * 100) }
func draftLimitTicks(mm float64) float64 { return math.Floor(mm*100 + 1e-7) }
func draftMM(ticks float64) float64      { return ticks / 100 }

func draftFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// draftMeasurement é measurement(): finito, no intervalo e com até duas casas.
func draftMeasurement(value, min, max float64) bool {
	return draftFinite(value) && value >= min && value <= max &&
		math.Abs(value-draftMM(draftTicks(value))) < 1e-9
}

func draftIntersects(start, size, other, otherSize float64) bool {
	return draftTicks(start) < draftTicks(other)+draftTicks(otherSize) &&
		draftTicks(other) < draftTicks(start)+draftTicks(size)
}

func draftOverlaps(left, right, otherLeft, otherRight float64) bool {
	return left < otherRight && otherLeft < right
}

// draftTrim é String.prototype.trim (usado pelo .trim() do zod): remove os
// espaços do JavaScript, que incluem U+FEFF e não incluem U+0085.
func draftTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		return r == '\uFEFF' || (unicode.IsSpace(r) && r != '\u0085')
	})
}

// draftTextLen é String.prototype.length: conta unidades UTF-16, como os
// limites .min/.max do zod.
func draftTextLen(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func draftShelfTotal(modules []FixtureModule) int {
	total := 0
	for _, module := range modules {
		total += len(module.Shelves)
	}
	return total
}

// planogramGeometryIssue é geometryError(dimensions, modules, draft). Devolve a
// mensagem do primeiro problema ou "" quando a geometria é válida.
func planogramGeometryIssue(dimensions Dimensions, modules []FixtureModule, draft bool) string {
	if !draft && (len(modules) < 1 || len(modules) > maxFixtureModules) {
		return fmt.Sprintf("O equipamento deve ter entre 1 e %d módulos.", maxFixtureModules)
	}
	if !draft && draftShelfTotal(modules) > maxFixtureShelves {
		return fmt.Sprintf("O equipamento aceita até %d prateleiras.", maxFixtureShelves)
	}

	moduleLimit := float64(maxDraftMeasurement)
	if draft {
		moduleLimit = maxDraftLayoutWidth
	}
	ordered := make([]FixtureModule, len(modules))
	copy(ordered, modules)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].X < ordered[j].X })

	ids := map[string]bool{}
	previousEnd := 0.0
	for _, module := range ordered {
		if module.ID == "" || ids[module.ID] {
			return "Os identificadores da geometria devem ser únicos."
		}
		ids[module.ID] = true
		if name := draftTrim(module.Name); name == "" || draftTextLen(name) > 80 {
			return "Revise o nome do módulo."
		}
		if !draftMeasurement(module.X, 0, moduleLimit) ||
			!draftMeasurement(module.Width, 0.01, maxDraftMeasurement) ||
			!draftMeasurement(module.Height, 0.01, maxDraftMeasurement) ||
			!draftMeasurement(module.Depth, 0.01, maxDraftMeasurement) {
			return fmt.Sprintf("Revise as medidas de %s. Use até duas casas decimais.", module.Name)
		}
		if draftTicks(module.X)+draftTicks(module.Width) > draftLimitTicks(dimensions.Width) ||
			draftTicks(module.Height) > draftLimitTicks(dimensions.Height) ||
			draftTicks(module.Depth) > draftLimitTicks(dimensions.Depth) {
			return fmt.Sprintf("%s ultrapassa as dimensões do equipamento.", module.Name)
		}
		if draftTicks(module.X) < previousEnd {
			return fmt.Sprintf("%s se sobrepõe a outro módulo.", module.Name)
		}
		previousEnd = draftTicks(module.X) + draftTicks(module.Width)

		for index, shelf := range module.Shelves {
			if shelf.ID == "" || ids[shelf.ID] {
				return "Os identificadores da geometria devem ser únicos."
			}
			ids[shelf.ID] = true
			if name := draftTrim(shelf.Name); name == "" || draftTextLen(name) > 80 {
				return "Revise o nome da prateleira."
			}
			if !draftMeasurement(shelf.X, 0, maxDraftMeasurement) ||
				!draftMeasurement(shelf.Elevation, 0, maxDraftMeasurement) ||
				!draftMeasurement(shelf.Width, 0.01, maxDraftMeasurement) ||
				!draftMeasurement(shelf.Depth, 0.01, maxDraftMeasurement) ||
				!draftMeasurement(shelf.Thickness, 0.01, maxDraftMeasurement) ||
				(shelf.CapacityKg != nil && !draftMeasurement(*shelf.CapacityKg, 0.01, maxDraftMeasurement)) {
				return fmt.Sprintf("Revise as medidas ou a capacidade de %s em %s.", shelf.Name, module.Name)
			}
			if draftTicks(shelf.X)+draftTicks(shelf.Width) > draftTicks(module.Width) ||
				draftTicks(shelf.Elevation)+draftTicks(shelf.Thickness) > draftTicks(module.Height) ||
				draftTicks(shelf.Depth) > draftTicks(module.Depth) {
				return fmt.Sprintf("%s ultrapassa os limites de %s.", shelf.Name, module.Name)
			}
			for _, other := range module.Shelves[:index] {
				if draftIntersects(shelf.X, shelf.Width, other.X, other.Width) &&
					draftIntersects(shelf.Elevation, shelf.Thickness, other.Elevation, other.Thickness) {
					return fmt.Sprintf("%s se sobrepõe a outra prateleira em %s.", shelf.Name, module.Name)
				}
			}
		}
	}
	return ""
}

// draftGeometryIssue é draftGeometryError: dimensões do planograma e a geometria
// em modo rascunho.
func draftGeometryIssue(dimensions Dimensions, modules []FixtureModule) string {
	if !draftMeasurement(dimensions.Width, 0.01, maxDraftLayoutWidth) ||
		!draftMeasurement(dimensions.Height, 0.01, maxDraftMeasurement) ||
		!draftMeasurement(dimensions.Depth, 0.01, maxDraftMeasurement) {
		return "Revise as dimensões do planograma. Use até duas casas decimais."
	}
	return planogramGeometryIssue(dimensions, modules, true)
}

// draftBounds é a área ocupada pelas gôndolas (draftBounds).
func draftBounds(modules []FixtureModule) Dimensions {
	if len(modules) == 0 {
		return defaultDraftDimensions
	}
	var bounds Dimensions
	for _, module := range modules {
		bounds.Width = math.Max(bounds.Width, draftMM(draftTicks(module.X)+draftTicks(module.Width)))
		bounds.Height = math.Max(bounds.Height, module.Height)
		bounds.Depth = math.Max(bounds.Depth, module.Depth)
	}
	return bounds
}

// draftHasShelves é hasShelves(): alguma gôndola com prateleira.
func draftHasShelves(modules []FixtureModule) bool {
	for _, module := range modules {
		if len(module.Shelves) > 0 {
			return true
		}
	}
	return false
}

// draftShelfTarget é o par { module, shelf } de shelfIndex().
type draftShelfTarget struct {
	module *FixtureModule
	shelf  *FixtureShelf
}

// draftShelfIndex é shelfIndex(): prateleira por ID. Com IDs repetidos, vale a
// última, como no Map do JavaScript.
func draftShelfIndex(modules []FixtureModule) map[string]draftShelfTarget {
	index := map[string]draftShelfTarget{}
	for i := range modules {
		module := &modules[i]
		shelves := module.Shelves
		for j := range shelves {
			index[shelves[j].ID] = draftShelfTarget{module: module, shelf: &shelves[j]}
		}
	}
	return index
}

// draftBlock é block(): o volume da exposição em ticks. Na rotação 90, largura e
// profundidade da embalagem trocam de eixo.
func draftBlock(p Placement) (width, height, depth float64) {
	w, d := p.Product.Dimensions.Width, p.Product.Dimensions.Depth
	if p.Rotation == 90 {
		w, d = d, w
	}
	return draftTicks(w) * float64(p.Facings),
		draftTicks(p.Product.Dimensions.Height) * float64(p.Stacks),
		draftTicks(d) * float64(p.Rows)
}

// draftLayoutIssue é layoutIssue(): confere prateleira, quantidades, posição,
// largura, profundidade, altura livre e colisões. "" quando a disposição é válida.
func draftLayoutIssue(shelves map[string]draftShelfTarget, placements []Placement) string {
	if len(placements) > maxDraftPlacements {
		return fmt.Sprintf("O rascunho aceita até %d exposições.", maxDraftPlacements)
	}
	type interval struct{ left, right float64 }
	ids := map[string]bool{}
	intervals := map[string][]interval{}
	for _, placement := range placements {
		name := placement.Product.Name
		target, ok := shelves[placement.ShelfID]
		if !ok {
			return fmt.Sprintf("A prateleira de %s está indisponível.", name)
		}
		if ids[placement.ID] {
			return "Há identificadores de exposição duplicados."
		}
		ids[placement.ID] = true
		module, shelf := target.module, target.shelf
		for _, count := range []int{placement.Facings, placement.Rows, placement.Stacks} {
			if count < 1 || count > maxDraftPlacementCount {
				return fmt.Sprintf("Use inteiros de 1 a %d para frentes, fileiras e pilhas de %s.", maxDraftPlacementCount, name)
			}
		}
		if !draftFinite(placement.X) || placement.X < 0 || math.Abs(placement.X-draftMM(draftTicks(placement.X))) > 1e-9 {
			return fmt.Sprintf("Informe uma posição horizontal válida para %s, com até duas casas decimais.", name)
		}
		width, height, depth := draftBlock(placement)
		for _, value := range []float64{width, height, depth} {
			if !draftFinite(value) || value < 1 {
				return fmt.Sprintf("Revise as dimensões de %s no catálogo.", name)
			}
		}

		left := draftTicks(placement.X)
		right := left + width
		if right > draftTicks(shelf.Width) {
			return fmt.Sprintf("%s ultrapassa a largura da prateleira.", name)
		}
		if depth > draftTicks(shelf.Depth) {
			return fmt.Sprintf("%s ultrapassa a profundidade da prateleira.", name)
		}
		absoluteLeft := left + draftTicks(shelf.X)
		absoluteRight := right + draftTicks(shelf.X)
		shelfTop := draftTicks(shelf.Elevation) + draftTicks(shelf.Thickness)
		ceiling := draftTicks(module.Height)
		for _, other := range module.Shelves {
			bottom := draftTicks(other.Elevation)
			start := draftTicks(other.X)
			if bottom >= shelfTop && draftOverlaps(absoluteLeft, absoluteRight, start, start+draftTicks(other.Width)) {
				ceiling = math.Min(ceiling, bottom)
			}
		}
		if shelfTop+height > ceiling {
			return fmt.Sprintf("%s ultrapassa a altura livre da prateleira.", name)
		}
		neighbors := intervals[shelf.ID]
		for _, other := range neighbors {
			if draftOverlaps(left, right, other.left, other.right) {
				return fmt.Sprintf("%s se sobrepõe a outra exposição.", name)
			}
		}
		intervals[shelf.ID] = append(neighbors, interval{left, right})
	}
	return ""
}
