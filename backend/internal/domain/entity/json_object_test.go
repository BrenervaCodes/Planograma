package entity_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/entity"
)

// A forma canonica: objeto. E o que a API devolve — decisao confirmada com o
// Matheus, registrada no DECISIONS.md.
func TestParseJSONObject_Objeto(t *testing.T) {
	got, err := entity.ParseJSONObject(json.RawMessage(`{"bays":2,"shelves":[]}`))
	require.NoError(t, err)

	assert.Equal(t, float64(2), got["bays"])
	assert.Empty(t, got["shelves"])
}

// A forma legada: o front guarda o layout com JSON.stringify, entao manda uma
// string carregando json. Aceitar as duas evita quebrar o que existe sem abandonar
// o tipo JSONB.
func TestParseJSONObject_StringComJSON(t *testing.T) {
	got, err := entity.ParseJSONObject(json.RawMessage(`"{\"bays\":1,\"shelves\":[{\"id\":\"s1\"}]}"`))
	require.NoError(t, err)

	assert.Equal(t, float64(1), got["bays"])
	shelves, ok := got["shelves"].([]any)
	require.True(t, ok)
	require.Len(t, shelves, 1)
}

func TestParseJSONObject_Vazio(t *testing.T) {
	for _, raw := range []string{`{}`, `""`, `"   "`} {
		got, err := entity.ParseJSONObject(json.RawMessage(raw))
		require.NoError(t, err, "entrada %s", raw)
		assert.Empty(t, got)
	}
}

func TestParseJSONObject_Invalido(t *testing.T) {
	for _, raw := range []string{
		`[1,2,3]`,      // array no lugar de objeto
		`123`,          // numero
		`"nao e json"`, // string sem json dentro
		`"{quebrado"`,  // string com json invalido
		`"[1,2]"`,      // string com array, nao objeto
	} {
		_, err := entity.ParseJSONObject(json.RawMessage(raw))
		assert.Error(t, err, "entrada %s deveria falhar", raw)
	}
}

// Ida e volta pelo banco.
func TestJSONObject_ValueEScan(t *testing.T) {
	original := entity.JSONObject{"bays": float64(3), "shelves": []any{}}

	v, err := original.Value()
	require.NoError(t, err)

	var lido entity.JSONObject
	require.NoError(t, lido.Scan(v))
	assert.Equal(t, float64(3), lido["bays"])
}

// A coluna e NOT NULL DEFAULT '{}': nil vira objeto vazio, nao NULL.
func TestJSONObject_NilViraObjetoVazio(t *testing.T) {
	v, err := entity.JSONObject(nil).Value()
	require.NoError(t, err)
	assert.Equal(t, "{}", v)
}

func TestJSONObject_ScanFormatos(t *testing.T) {
	var o entity.JSONObject

	require.NoError(t, o.Scan([]byte(`{"a":1}`)))
	assert.Equal(t, float64(1), o["a"])

	require.NoError(t, o.Scan(`{"b":2}`))
	assert.Equal(t, float64(2), o["b"])

	require.NoError(t, o.Scan([]byte(``)))
	assert.Empty(t, o)

	require.NoError(t, o.Scan(nil))
	assert.Nil(t, o)

	assert.Error(t, o.Scan([]byte(`{quebrado`)))
	assert.Error(t, o.Scan(12345))
}

// O planograma sai com layout_data como **objeto**, e sem os campos internos.
func TestPlanogram_SerializacaoDoContrato(t *testing.T) {
	p := entity.Planogram{
		Name:       "Bebidas",
		Status:     "Rascunho",
		LayoutData: entity.JSONObject{"bays": float64(1), "shelves": []any{}},
	}

	out, err := json.Marshal(p)
	require.NoError(t, err)

	var body map[string]any
	require.NoError(t, json.Unmarshal(out, &body))

	layout, ok := body["layout_data"].(map[string]any)
	require.True(t, ok, "layout_data tem que ser objeto, nao string")
	assert.Equal(t, float64(1), layout["bays"])

	assert.Contains(t, body, "created_date")
	assert.Contains(t, body, "version")
	assert.Contains(t, body, "total_products")
	for _, campo := range []string{"created_by", "updated_by", "created_at", "updated_at"} {
		assert.NotContains(t, body, campo)
	}
	// Planograma nao tem deleted_at: o DELETE e definitivo.
	assert.NotContains(t, body, "deleted_at")
}
