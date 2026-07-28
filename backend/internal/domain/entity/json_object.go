package entity

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
)

// JSONObject mapeia uma coluna JSONB.
//
// O `layout_data` do planograma fica JSONB e **nao** normalizado em tabelas
// (§2.1): a forma do layout — coordenada explicita contra lista ordenada — e
// decisao de dominio ainda aberta, e normalizar agora seria escolher por
// antecipacao.
type JSONObject map[string]any

// GormDataType diz ao GORM que a coluna e jsonb. Sem isto ele olharia um map e
// tentaria inferir sozinho.
func (JSONObject) GormDataType() string { return "jsonb" }

// Scan le o jsonb do Postgres.
func (o *JSONObject) Scan(src any) error {
	if src == nil {
		*o = nil
		return nil
	}

	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("layout_data: nao sei ler %T", src)
	}

	if len(raw) == 0 {
		*o = JSONObject{}
		return nil
	}

	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return fmt.Errorf("layout_data: jsonb ilegivel: %w", err)
	}
	*o = parsed
	return nil
}

// Value serializa para o banco.
func (o JSONObject) Value() (driver.Value, error) {
	if o == nil {
		// A coluna e NOT NULL DEFAULT '{}': nil vira objeto vazio, nao NULL.
		return "{}", nil
	}
	out, err := json.Marshal(map[string]any(o))
	if err != nil {
		return nil, fmt.Errorf("layout_data: serializar: %w", err)
	}
	return string(out), nil
}

// ParseJSONObject aceita as duas formas que chegam pela API:
//
//   - objeto: `{"bays":1,...}` — a forma canonica, e o que devolvemos
//   - string com json dentro: `"{\"bays\":1}"` — o que o front manda hoje, porque
//     ele guarda o layout com JSON.stringify
//
// Aceitar as duas evita quebrar o que existe sem abandonar o tipo JSONB.
func ParseJSONObject(raw json.RawMessage) (JSONObject, error) {
	trimmed := strings.TrimSpace(string(raw))

	// Forma legada: string carregando json.
	if strings.HasPrefix(trimmed, `"`) {
		var inner string
		if err := json.Unmarshal(raw, &inner); err != nil {
			return nil, fmt.Errorf("esperava objeto json ou string com json: %w", err)
		}
		inner = strings.TrimSpace(inner)
		if inner == "" {
			return JSONObject{}, nil
		}

		var parsed map[string]any
		if err := json.Unmarshal([]byte(inner), &parsed); err != nil {
			return nil, fmt.Errorf("a string nao contem um objeto json valido: %w", err)
		}
		return parsed, nil
	}

	// Forma canonica: objeto.
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("esperava um objeto json: %w", err)
	}
	return parsed, nil
}
