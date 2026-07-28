package service

import (
	"context"

	"github.com/shopspring/decimal"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
)

// As invariantes abaixo sao de **sanidade de dado**, nao regra fisica de
// planograma. Transbordo, peso por prateleira, facing minimo e empilhamento
// continuam fora de escopo (§10) — sao decisoes de dominio ainda abertas.
//
// Tudo aqui devolve 422: o formato ja passou (o handler cuidou disso), o que falha
// e a coerencia entre valores.

// storeInvariant valida os numeros de uma loja.
func storeInvariant(_ context.Context, _ authz.Actor, changes entity.Changes, current *entity.Store) error {
	var details []derr.Detail

	details = appendNonNegative(details, changes, "sales_area", "sales_area")
	details = appendNonNegative(details, changes, "num_aisles", "num_aisles")

	_ = current
	return unprocessableIf(details, "dados da loja incoerentes")
}

// equipmentInvariant valida dimensoes e prateleiras.
func equipmentInvariant(_ context.Context, _ authz.Actor, changes entity.Changes, current *entity.Equipment) error {
	var details []derr.Detail

	// Altura e largura zeradas fariam um equipamento sem area util: o editor
	// dividiria por zero ao calcular ocupacao.
	details = appendPositive(details, changes, "height", "height")
	details = appendPositive(details, changes, "width", "width")
	details = appendNonNegative(details, changes, "depth_cm", "depth_cm")
	details = appendNonNegative(details, changes, "max_weight_per_shelf", "max_weight_per_shelf")

	shelves, hasShelves := intFrom(changes, "num_shelves")
	if !hasShelves && current != nil {
		shelves, hasShelves = int64(current.NumShelves), true
	}
	if hasShelves && (shelves < 1 || shelves > maxShelves) {
		details = append(details, derr.Detail{
			Field: "num_shelves", Code: "out_of_range",
			Message: "precisa estar entre 1 e 30",
		})
	}

	// shelf_heights, quando informado, tem que ter uma altura por prateleira. Nao e
	// regra fisica: e coerencia entre dois campos do mesmo registro.
	if raw, ok := changes["shelf_heights"]; ok && raw != nil {
		heights, isArray := raw.(entity.DecimalArray)
		if isArray && hasShelves && int64(len(heights)) != shelves {
			details = append(details, derr.Detail{
				Field: "shelf_heights", Code: "length_mismatch",
				Message: "precisa ter uma altura por prateleira (num_shelves)",
			})
		}
	}

	return unprocessableIf(details, "dados do equipamento incoerentes")
}

// maxShelves e um teto de sanidade, nao regra de negocio: acima disso e typo.
const maxShelves = 30

// productInvariant valida faixas e pares min/max.
func productInvariant(_ context.Context, _ authz.Actor, changes entity.Changes, current *entity.Product) error {
	var details []derr.Detail

	for _, field := range []string{"weight", "height", "width", "depth", "volume", "price", "cost", "monthly_sales"} {
		details = appendNonNegative(details, changes, field, field)
	}
	for _, field := range []string{"min_facing", "max_facing", "min_stock", "max_stock"} {
		details = appendNonNegative(details, changes, field, field)
	}

	details = appendMinMax(details, changes, currentInt(current, "min_facing"), currentInt(current, "max_facing"),
		"min_facing", "max_facing")
	details = appendMinMax(details, changes, currentInt(current, "min_stock"), currentInt(current, "max_stock"),
		"min_stock", "max_stock")

	return unprocessableIf(details, "dados do produto incoerentes")
}

func currentInt(p *entity.Product, field string) *int {
	if p == nil {
		return nil
	}
	switch field {
	case "min_facing":
		return p.MinFacing
	case "max_facing":
		return p.MaxFacing
	case "min_stock":
		return p.MinStock
	case "max_stock":
		return p.MaxStock
	default:
		return nil
	}
}

// appendMinMax compara o par min/max considerando o estado atual, para um PATCH que
// muda so um dos dois ainda ser validado contra o outro.
func appendMinMax(
	details []derr.Detail, changes entity.Changes,
	currentMin, currentMax *int, minField, maxField string,
) []derr.Detail {
	minVal, hasMin := intFrom(changes, minField)
	if !hasMin && currentMin != nil {
		minVal, hasMin = int64(*currentMin), true
	}
	maxVal, hasMax := intFrom(changes, maxField)
	if !hasMax && currentMax != nil {
		maxVal, hasMax = int64(*currentMax), true
	}

	// Se o PATCH apagou um dos dois (null explicito), nao ha par para comparar.
	if v, ok := changes[minField]; ok && v == nil {
		hasMin = false
	}
	if v, ok := changes[maxField]; ok && v == nil {
		hasMax = false
	}

	if hasMin && hasMax && minVal > maxVal {
		details = append(details, derr.Detail{
			Field: minField, Code: "greater_than_max",
			Message: minField + " nao pode ser maior que " + maxField,
		})
	}
	return details
}

func appendPositive(details []derr.Detail, changes entity.Changes, field, name string) []derr.Detail {
	if d, ok := decimalFrom(changes, field); ok && !d.IsPositive() {
		details = append(details, derr.Detail{
			Field: name, Code: "not_positive", Message: "precisa ser maior que zero",
		})
	}
	if n, ok := intFrom(changes, field); ok && n <= 0 {
		details = append(details, derr.Detail{
			Field: name, Code: "not_positive", Message: "precisa ser maior que zero",
		})
	}
	return details
}

func appendNonNegative(details []derr.Detail, changes entity.Changes, field, name string) []derr.Detail {
	if d, ok := decimalFrom(changes, field); ok && d.IsNegative() {
		details = append(details, derr.Detail{
			Field: name, Code: "negative", Message: "nao pode ser negativo",
		})
	}
	if n, ok := intFrom(changes, field); ok && n < 0 {
		details = append(details, derr.Detail{
			Field: name, Code: "negative", Message: "nao pode ser negativo",
		})
	}
	return details
}

func decimalFrom(changes entity.Changes, field string) (decimal.Decimal, bool) {
	v, ok := changes[field]
	if !ok || v == nil {
		return decimal.Decimal{}, false
	}
	d, ok := v.(decimal.Decimal)
	return d, ok
}

func intFrom(changes entity.Changes, field string) (int64, bool) {
	v, ok := changes[field]
	if !ok || v == nil {
		return 0, false
	}
	n, ok := v.(int64)
	return n, ok
}

func unprocessableIf(details []derr.Detail, msg string) error {
	if len(details) == 0 {
		return nil
	}
	return derr.Unprocessable(msg, details...)
}
