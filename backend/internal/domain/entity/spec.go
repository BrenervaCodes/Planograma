package entity

import "github.com/shopspring/decimal"

// init configura como todo decimal desta aplicacao vai para o JSON.
//
// O default do shopspring/decimal e emitir string ("8.99"). As telas mandam
// numero e leem numero (`Number(product.price).toFixed(2)`), entao emitir numero
// mantem o contrato do base44Client. E global de proposito: uma unica forma de
// serializar dinheiro e dimensao em todo o processo.
func init() {
	decimal.MarshalJSONWithoutQuotes = true
}

// FieldKind e o tipo de um campo no contrato da API. Dirige a conversao do JSON
// para o valor que vai ao banco.
type FieldKind int

const (
	KindString FieldKind = iota
	KindInt
	KindDecimal
	// KindDecimalArray e o NUMERIC[] de equipment.shelf_heights. Aceita array e
	// tambem CSV, que e o que as telas mandam hoje.
	KindDecimalArray
	// KindUUID e uma FK (planograms.store_id, equipment_id).
	KindUUID
	// KindJSON e o JSONB de planograms.layout_data. Aceita objeto e tambem string
	// com json dentro, que e o que o front manda hoje.
	KindJSON
)

// Field descreve um campo gravavel.
type Field struct {
	// Column e a coluna real. O nome na API pode diferir (created_date).
	Column string
	Kind   FieldKind
	// Nullable diz se o campo aceita null (e string vazia, que as telas mandam
	// para campo numerico em branco).
	Nullable bool
	// MaxLen limita string, para falhar com 400 em vez de deixar o banco cortar
	// ou estourar. 0 = sem limite.
	MaxLen int
}

// Spec e a definicao completa de um recurso CRUD: o que da para gravar, ordenar,
// buscar e filtrar.
//
// Uma unica fonte de verdade por entidade. Sem isso, "quais campos existem"
// ficaria espalhado entre handler, service e repository, e a primeira divergencia
// seria um campo aceito no POST que o PATCH rejeita.
type Spec struct {
	// Name e o nome do recurso, usado em log.
	Name string
	// NotFound e a mensagem completa do 404. Fica no Spec para a concordancia sair
	// certa: "loja nao encontrada", "produto nao encontrado".
	NotFound string
	Table    string

	// Fields e a whitelist de escrita (POST e PATCH). Chave = nome na API.
	Fields map[string]Field
	// Required sao os campos obrigatorios no POST, espelhando as colunas NOT NULL.
	Required []string

	// Sortable mapeia o valor de `order` para a coluna real. Sem esta whitelist o
	// parametro seria injecao de SQL.
	Sortable map[string]string
	// DefaultOrder e usado quando `order` nao vem.
	DefaultOrder string

	// Search sao as colunas de texto varridas por `q` com ILIKE.
	Search []string
	// Filters mapeia query param para coluna, com igualdade exata.
	Filters map[string]string

	// ScopeColumn e a coluna usada pelo escopo por loja. Vazio = catalogo global,
	// sem escopo.
	ScopeColumn string

	// HardDelete diz que o DELETE remove a linha, em vez de marcar deleted_at.
	// Vale para planograms, que **nao tem** a coluna (§6.3). O zero value e o caso
	// comum (soft delete), para uma entidade nova nao virar hard delete por
	// esquecimento.
	HardDelete bool

	// Dependents sao as checagens feitas antes do DELETE. Se alguma contar mais que
	// zero, a resposta e 409 com a contagem.
	Dependents []Dependent
}

// Dependent e uma dependencia que impede o DELETE.
type Dependent struct {
	// Field e o nome que aparece no `details` da resposta.
	Field string
	// Table e Column formam a contagem: SELECT count(*) FROM Table WHERE Column = id
	Table  string
	Column string
	// Message e o texto do 409, com um %d para a contagem.
	Message string
}

// Writable diz se o campo pode ser gravado, e devolve a definicao.
func (s Spec) Writable(name string) (Field, bool) {
	f, ok := s.Fields[name]
	return f, ok
}
