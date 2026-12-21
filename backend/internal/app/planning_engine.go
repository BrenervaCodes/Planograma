package app

import (
	"fmt"
	"math"
)

// Porte do motor do editor usado pelo servidor para validar rascunhos:
// geometryError, draftGeometryError e draftBounds (src/engine/fixture-geometry.ts),
// shelfIndex e layoutIssue (src/engine/planogram.ts). A aritmética é a mesma do
// JavaScript: medidas em milímetros com até duas casas, comparadas em centésimos
// de milímetro ("ticks"), tudo em float64. As mensagens são as do motor, porque a
// interface as exibe como vêm da API.
//
// A validação da geometria (geometryError, com a aritmética em ticks) é a mesma
// do modelo de equipamento, em operations_geometry.go; aqui ficam o que é só do
// rascunho: dimensões do planograma, área ocupada e disposição dos produtos.

const (
	// maxDraftPlacements e maxDraftPlacementCount são maxPlacements e
	// maxPlacementCount de src/contracts/planning.ts.
	maxDraftPlacements     = 500
	maxDraftPlacementCount = 100
	// maxDraftMeasurement é o teto padrão de measurement() (mm).
	maxDraftMeasurement = 30000
)

// maxDraftLayoutWidth é Number.MAX_SAFE_INTEGER / 100: o rascunho cresce com as
// gôndolas, sem o teto de 30 m do modelo de equipamento.
var maxDraftLayoutWidth = float64(1<<53-1) / 100

// defaultDraftDimensions é a área do modelo vazio (defaultDraftDimensions).
var defaultDraftDimensions = Dimensions{Width: 1300, Height: 1800, Depth: 450}

func draftMM(ticks float64) float64 { return ticks / 100 }

func draftFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func draftOverlaps(left, right, otherLeft, otherRight float64) bool {
	return left < otherRight && otherLeft < right
}

// draftGeometryIssue é draftGeometryError: dimensões do planograma e a geometria
// em modo rascunho.
func draftGeometryIssue(dimensions Dimensions, modules []FixtureModule) string {
	if !geometryMeasurement(dimensions.Width, 0.01, maxDraftLayoutWidth) ||
		!geometryMeasurement(dimensions.Height, 0.01, maxDraftMeasurement) ||
		!geometryMeasurement(dimensions.Depth, 0.01, maxDraftMeasurement) {
		return "Revise as dimensões do planograma. Use até duas casas decimais."
	}
	return geometryError(dimensions, modules, true)
}

// draftBounds é a área ocupada pelas gôndolas (draftBounds).
func draftBounds(modules []FixtureModule) Dimensions {
	if len(modules) == 0 {
		return defaultDraftDimensions
	}
	var bounds Dimensions
	for _, module := range modules {
		bounds.Width = math.Max(bounds.Width, draftMM(geometryTicks(module.X)+geometryTicks(module.Width)))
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
	return geometryTicks(w) * float64(p.Facings),
		geometryTicks(p.Product.Dimensions.Height) * float64(p.Stacks),
		geometryTicks(d) * float64(p.Rows)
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
		if !draftFinite(placement.X) || placement.X < 0 || math.Abs(placement.X-draftMM(geometryTicks(placement.X))) > 1e-9 {
			return fmt.Sprintf("Informe uma posição horizontal válida para %s, com até duas casas decimais.", name)
		}
		width, height, depth := draftBlock(placement)
		for _, value := range []float64{width, height, depth} {
			if !draftFinite(value) || value < 1 {
				return fmt.Sprintf("Revise as dimensões de %s no catálogo.", name)
			}
		}

		left := geometryTicks(placement.X)
		right := left + width
		if right > geometryTicks(shelf.Width) {
			return fmt.Sprintf("%s ultrapassa a largura da prateleira.", name)
		}
		if depth > geometryTicks(shelf.Depth) {
			return fmt.Sprintf("%s ultrapassa a profundidade da prateleira.", name)
		}
		absoluteLeft := left + geometryTicks(shelf.X)
		absoluteRight := right + geometryTicks(shelf.X)
		shelfTop := geometryTicks(shelf.Elevation) + geometryTicks(shelf.Thickness)
		ceiling := geometryTicks(module.Height)
		for _, other := range module.Shelves {
			bottom := geometryTicks(other.Elevation)
			start := geometryTicks(other.X)
			if bottom >= shelfTop && draftOverlaps(absoluteLeft, absoluteRight, start, start+geometryTicks(other.Width)) {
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
