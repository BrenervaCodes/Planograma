package platform

import (
	"net/url"
	"strconv"
	"strings"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
)

const (
	// DefaultListLimit cobre as telas atuais, que pedem 100 e 200.
	DefaultListLimit = 200
	// MaxListLimit e o teto. Sem teto, `limit=99999999` e um jeito de derrubar o
	// processo com uma requisicao.
	MaxListLimit = 1000
)

// ParseListQuery valida `order`, `limit`, `q` e os filtros contra o Spec.
//
// Nada aqui monta SQL: devolve colunas escolhidas de uma whitelist, e quem monta a
// query usa placeholders. Sem a whitelist, `order` seria injecao de SQL — nao ha
// como parametrizar um ORDER BY.
func ParseListQuery(values url.Values, spec entity.Spec) (entity.ListQuery, error) {
	q := entity.ListQuery{Limit: DefaultListLimit, Filters: map[string]string{}}
	var details []derr.Detail

	rawOrder := strings.TrimSpace(values.Get("order"))
	if rawOrder == "" {
		rawOrder = spec.DefaultOrder
	}
	order, orderDetails := parseOrder(rawOrder, spec.Sortable)
	q.Order = order
	details = append(details, orderDetails...)

	if raw := strings.TrimSpace(values.Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		switch {
		case err != nil:
			details = append(details, derr.Detail{
				Field: "limit", Code: "invalid", Message: "precisa ser um numero inteiro",
			})
		case n <= 0:
			details = append(details, derr.Detail{
				Field: "limit", Code: "invalid", Message: "precisa ser maior que zero",
			})
		case n > MaxListLimit:
			details = append(details, derr.Detail{
				Field: "limit", Code: "too_large",
				Message: "o maximo e " + strconv.Itoa(MaxListLimit),
			})
		default:
			q.Limit = n
		}
	}

	q.Search = strings.TrimSpace(values.Get("q"))

	for param, column := range spec.Filters {
		if raw := strings.TrimSpace(values.Get(param)); raw != "" {
			q.Filters[column] = raw
		}
	}

	if len(details) > 0 {
		return entity.ListQuery{}, derr.Validation("parametros de listagem invalidos", details...)
	}
	return q, nil
}

func parseOrder(raw string, sortable map[string]string) ([]entity.OrderTerm, []derr.Detail) {
	var (
		terms   []entity.OrderTerm
		details []derr.Detail
	)

	// Varios campos separados por virgula: `order=status,-created_date`.
	for _, part := range strings.Split(raw, ",") {
		field := strings.TrimSpace(part)
		if field == "" {
			continue
		}

		desc := strings.HasPrefix(field, "-")
		field = strings.TrimPrefix(field, "-")

		column, ok := sortable[field]
		if !ok {
			details = append(details, derr.Detail{
				Field: "order", Code: "not_sortable", Message: field,
			})
			continue
		}
		terms = append(terms, entity.OrderTerm{Column: column, Desc: desc})
	}
	return terms, details
}
