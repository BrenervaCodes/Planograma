package entity

import (
	"sort"
	"strings"
)

// O vocabulario de consulta mora no dominio; quem traduz HTTP para ele e o
// platform (ParseListQuery, BuildChanges). Assim as interfaces de repository
// dependem so do dominio, e nao do pacote de infraestrutura.

// OrderTerm e um termo de ordenacao **ja validado** contra a whitelist da
// entidade. Column nunca vem de texto cru do cliente.
type OrderTerm struct {
	Column string
	Desc   bool
}

// ListQuery e uma listagem parseada e validada.
type ListQuery struct {
	Order  []OrderTerm
	Limit  int
	Search string
	// Filters mapeia coluna real -> valor exato.
	Filters map[string]string
}

// OrderSQL devolve a clausula ORDER BY.
//
// A concatenacao e segura porque as colunas sairam da whitelist do Spec — e nao
// existe forma de parametrizar ORDER BY em SQL.
func (q ListQuery) OrderSQL() string {
	if len(q.Order) == 0 {
		return ""
	}
	parts := make([]string, 0, len(q.Order))
	for _, t := range q.Order {
		dir := " ASC"
		if t.Desc {
			dir = " DESC"
		}
		parts = append(parts, `"`+t.Column+`"`+dir)
	}
	return strings.Join(parts, ", ")
}

// Changes e o conjunto de colunas a gravar: coluna real -> valor.
//
// Chave ausente no JSON **nao** entra no mapa (nao mexe no campo); `null`
// explicito entra com nil (apaga o campo). Essa e a diferenca entre PATCH de
// verdade e "PUT disfarcado", e um mapa e a unica forma de representa-la — com
// struct de ponteiros nao se distingue `null` de ausente.
type Changes map[string]any

// Columns devolve as colunas presentes, ordenadas. Existe para log e mensagem
// deterministicos.
func (c Changes) Columns() []string {
	out := make([]string, 0, len(c))
	for k := range c {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
