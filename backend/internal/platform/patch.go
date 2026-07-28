package platform

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
)

// DecodeBody le o corpo como JSON em chaves cruas, sem interpretar valor.
func DecodeBody(r *http.Request) (map[string]json.RawMessage, error) {
	var raw map[string]json.RawMessage
	if err := DecodeJSON(r, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// BuildChanges valida as chaves contra a whitelist do Spec e converte cada valor
// para o que vai ao banco.
//
// `partial = true` e o PATCH: chave ausente simplesmente nao aparece no resultado.
// `partial = false` e o POST: os campos de Spec.Required tem que estar presentes e
// nao nulos.
func BuildChanges(raw map[string]json.RawMessage, spec entity.Spec, partial bool) (entity.Changes, error) {
	changes := make(entity.Changes, len(raw))
	var details []derr.Detail

	// Chave desconhecida e erro, nao silencio: um typo no front (`descripton`)
	// seria gravado como "nao mudou nada" e ninguem descobriria.
	for name, value := range raw {
		field, ok := spec.Writable(name)
		if !ok {
			details = append(details, derr.Detail{
				Field: name, Code: "unknown_field",
				Message: "campo desconhecido ou nao gravavel",
			})
			continue
		}

		converted, err := convertField(field, value)
		if err != nil {
			details = append(details, derr.Detail{
				Field: name, Code: "invalid", Message: err.Error(),
			})
			continue
		}
		if converted == nil && !field.Nullable {
			details = append(details, derr.Detail{
				Field: name, Code: "not_nullable",
				Message: "este campo nao aceita valor vazio",
			})
			continue
		}
		changes[field.Column] = converted
	}

	if !partial {
		for _, name := range spec.Required {
			field := spec.Fields[name]
			if v, ok := changes[field.Column]; !ok || v == nil {
				details = append(details, derr.Detail{
					Field: name, Code: "required", Message: "campo obrigatorio",
				})
			}
		}
	}

	if len(details) > 0 {
		sort.Slice(details, func(i, j int) bool { return details[i].Field < details[j].Field })
		return nil, derr.Validation("dados invalidos", details...)
	}
	if partial && len(changes) == 0 {
		return nil, derr.Validation("nenhum campo para atualizar")
	}
	return changes, nil
}

// convertField transforma o JSON cru no valor do banco. nil significa NULL.
//
// String vazia conta como NULL em campo nullable. Isso e **compatibilidade com as
// telas**, nao conveniencia: elas mandam `""` para campo numerico em branco,
// porque a conversao no front e guardada (`if (data[key]) data[key] = Number(...)`).
// Recusar isso com 400 quebraria todo save com um opcional vazio.
func convertField(field entity.Field, raw json.RawMessage) (any, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "null" {
		return nil, nil
	}

	switch field.Kind {
	case entity.KindString:
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("esperava texto")
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, nil
		}
		if field.MaxLen > 0 && utf8.RuneCountInString(s) > field.MaxLen {
			return nil, fmt.Errorf("no maximo %d caracteres", field.MaxLen)
		}
		return s, nil

	case entity.KindInt:
		n, empty, err := numericFromJSON(trimmed, raw)
		if err != nil || empty {
			return nil, err
		}
		if !n.IsInteger() {
			return nil, fmt.Errorf("esperava um numero inteiro")
		}
		return n.IntPart(), nil

	case entity.KindDecimal:
		n, empty, err := numericFromJSON(trimmed, raw)
		if err != nil || empty {
			return nil, err
		}
		return n, nil

	case entity.KindUUID:
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("esperava um uuid em texto")
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, nil
		}
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, fmt.Errorf("%q nao e um uuid valido", s)
		}
		return id, nil

	case entity.KindJSON:
		obj, err := entity.ParseJSONObject(raw)
		if err != nil {
			return nil, err
		}
		return obj, nil

	case entity.KindDecimalArray:
		arr, err := entity.ParseDecimalArray(raw)
		if err != nil {
			return nil, err
		}
		if len(arr) == 0 {
			return nil, nil
		}
		return arr, nil

	default:
		return nil, fmt.Errorf("tipo de campo nao suportado")
	}
}

// numericFromJSON aceita numero (`12.5`) e numero em string (`"12.5"`), e trata
// string vazia como ausencia de valor.
func numericFromJSON(trimmed string, raw json.RawMessage) (decimal.Decimal, bool, error) {
	if strings.HasPrefix(trimmed, `"`) {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return decimal.Decimal{}, false, fmt.Errorf("esperava um numero")
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return decimal.Decimal{}, true, nil
		}
		d, err := decimal.NewFromString(s)
		if err != nil {
			return decimal.Decimal{}, false, fmt.Errorf("%q nao e um numero", s)
		}
		return d, false, nil
	}

	var d decimal.Decimal
	if err := json.Unmarshal(raw, &d); err != nil {
		return decimal.Decimal{}, false, fmt.Errorf("esperava um numero")
	}
	return d, false, nil
}
