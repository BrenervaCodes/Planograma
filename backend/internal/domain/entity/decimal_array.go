package entity

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// DecimalArray mapeia a coluna NUMERIC[] (equipment.shelf_heights).
//
// Nao usa float: alturas de prateleira sao dimensao, e o §2.1 proibe float para
// dimensao e dinheiro.
type DecimalArray []decimal.Decimal

// GormDataType diz ao GORM qual e o tipo desta coluna.
//
// Sem isto o GORM olha `[]decimal.Decimal`, ve um slice de struct e tenta tratar
// como relacao has-many, falhando com "define a valid foreign key for relations or
// implement the Valuer/Scanner interface" — mesmo com Value/Scan implementados,
// porque a inferencia dele chama Value() no valor zero (nil) e nao aprende nada.
//
// So tags de struct e este metodo; nada aqui cria tabela. As migrations continuam
// sendo SQL versionado com goose.
func (DecimalArray) GormDataType() string { return "numeric[]" }

// Scan le o literal de array do Postgres (`{45.00,45.00}`).
func (a *DecimalArray) Scan(src any) error {
	if src == nil {
		*a = nil
		return nil
	}

	var raw string
	switch v := src.(type) {
	case []byte:
		raw = string(v)
	case string:
		raw = v
	default:
		return fmt.Errorf("shelf_heights: nao sei ler %T", src)
	}

	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "{")
	raw = strings.TrimSuffix(raw, "}")
	if raw == "" {
		*a = DecimalArray{}
		return nil
	}

	parts := strings.Split(raw, ",")
	out := make(DecimalArray, 0, len(parts))
	for _, p := range parts {
		p = strings.Trim(strings.TrimSpace(p), `"`)
		if p == "" || strings.EqualFold(p, "NULL") {
			continue
		}
		d, err := decimal.NewFromString(p)
		if err != nil {
			return fmt.Errorf("shelf_heights: valor %q invalido: %w", p, err)
		}
		out = append(out, d)
	}
	*a = out
	return nil
}

// Value escreve o literal de array do Postgres.
func (a DecimalArray) Value() (driver.Value, error) {
	if a == nil {
		return nil, nil
	}
	parts := make([]string, 0, len(a))
	for _, d := range a {
		parts = append(parts, d.String())
	}
	return "{" + strings.Join(parts, ",") + "}", nil
}

// MarshalJSON emite um array de numeros.
func (a DecimalArray) MarshalJSON() ([]byte, error) {
	if a == nil {
		return []byte("null"), nil
	}
	out, err := json.Marshal([]decimal.Decimal(a))
	if err != nil {
		return nil, fmt.Errorf("serializar shelf_heights: %w", err)
	}
	return out, nil
}

// ParseDecimalArray aceita as duas formas que chegam pela API:
//
//   - array de numeros: `[45, 45.5]` — a forma canonica, que e o que devolvemos
//   - CSV em string: `"45,45.5"` — o que as telas mandam hoje
//
// Aceitar as duas evita quebrar as telas atuais sem abandonar o tipo NUMERIC[],
// que foi uma mudanca deliberada do plano.
func ParseDecimalArray(raw json.RawMessage) (DecimalArray, error) {
	trimmed := strings.TrimSpace(string(raw))

	// Forma canonica: array.
	if strings.HasPrefix(trimmed, "[") {
		var nums []decimal.Decimal
		if err := json.Unmarshal(raw, &nums); err != nil {
			return nil, fmt.Errorf("array de numeros invalido: %w", err)
		}
		return DecimalArray(nums), nil
	}

	// Forma legada: string com CSV.
	var csv string
	if err := json.Unmarshal(raw, &csv); err != nil {
		return nil, fmt.Errorf("esperava array de numeros ou string csv: %w", err)
	}
	if strings.TrimSpace(csv) == "" {
		return DecimalArray{}, nil
	}

	parts := strings.Split(csv, ",")
	out := make(DecimalArray, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		d, err := decimal.NewFromString(p)
		if err != nil {
			return nil, fmt.Errorf("valor %q nao e um numero", p)
		}
		out = append(out, d)
	}
	return out, nil
}
