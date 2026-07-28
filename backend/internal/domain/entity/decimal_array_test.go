package entity_test

import (
	"encoding/json"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/entity"
)

func TestParseDecimalArray_Array(t *testing.T) {
	got, err := entity.ParseDecimalArray(json.RawMessage(`[45, 45.5, 50]`))
	require.NoError(t, err)

	require.Len(t, got, 3)
	assert.True(t, decimal.RequireFromString("45").Equal(got[0]))
	assert.True(t, decimal.RequireFromString("45.5").Equal(got[1]))
}

// As telas mandam CSV (`"45,45,45,45"`), porque shelf_heights e um input de texto.
// A coluna e NUMERIC[], mudanca deliberada do plano — aceitar as duas formas evita
// quebrar o que existe hoje sem abandonar o tipo.
func TestParseDecimalArray_CSV(t *testing.T) {
	got, err := entity.ParseDecimalArray(json.RawMessage(`"45,45,45,45"`))
	require.NoError(t, err)
	assert.Len(t, got, 4)

	comEspaco, err := entity.ParseDecimalArray(json.RawMessage(`" 45 , 45.5 "`))
	require.NoError(t, err)
	require.Len(t, comEspaco, 2)
	assert.True(t, decimal.RequireFromString("45.5").Equal(comEspaco[1]))
}

func TestParseDecimalArray_Vazio(t *testing.T) {
	for _, raw := range []string{`""`, `"   "`, `[]`, `","`} {
		got, err := entity.ParseDecimalArray(json.RawMessage(raw))
		require.NoError(t, err, "entrada %s", raw)
		assert.Empty(t, got)
	}
}

func TestParseDecimalArray_Invalido(t *testing.T) {
	for _, raw := range []string{`"45,abc"`, `[45,"abc"]`, `{"a":1}`, `true`, `"x"`} {
		_, err := entity.ParseDecimalArray(json.RawMessage(raw))
		assert.Error(t, err, "entrada %s deveria falhar", raw)
	}
}

// Ida e volta pelo banco: Value escreve o literal do Postgres, Scan le de volta.
func TestDecimalArray_ValueEScan(t *testing.T) {
	original := entity.DecimalArray{
		decimal.RequireFromString("45.00"),
		decimal.RequireFromString("30.50"),
	}

	v, err := original.Value()
	require.NoError(t, err)
	assert.Equal(t, "{45,30.5}", v)

	var lido entity.DecimalArray
	require.NoError(t, lido.Scan(v))
	require.Len(t, lido, 2)
	assert.True(t, original[0].Equal(lido[0]))
	assert.True(t, original[1].Equal(lido[1]))
}

func TestDecimalArray_ScanFormatosDoPostgres(t *testing.T) {
	tests := map[string]int{
		`{45.00,45.00,45.00,45.00}`: 4,
		`{}`:                        0,
		`{1}`:                       1,
		`{"45.5","30"}`:             2,
	}

	for raw, want := range tests {
		t.Run(raw, func(t *testing.T) {
			var a entity.DecimalArray
			require.NoError(t, a.Scan([]byte(raw)))
			assert.Len(t, a, want)
		})
	}
}

func TestDecimalArray_ScanNull(t *testing.T) {
	a := entity.DecimalArray{decimal.NewFromInt(1)}
	require.NoError(t, a.Scan(nil))
	assert.Nil(t, a)

	v, err := entity.DecimalArray(nil).Value()
	require.NoError(t, err)
	assert.Nil(t, v)
}

func TestDecimalArray_ScanInvalido(t *testing.T) {
	var a entity.DecimalArray
	assert.Error(t, a.Scan([]byte(`{45,abc}`)))
	assert.Error(t, a.Scan(12345))
}

// Sai como array de **numeros**, nao de strings: e o que as telas leem.
func TestDecimalArray_MarshalJSON(t *testing.T) {
	a := entity.DecimalArray{
		decimal.RequireFromString("45"),
		decimal.RequireFromString("45.5"),
	}

	out, err := json.Marshal(a)
	require.NoError(t, err)
	assert.JSONEq(t, `[45,45.5]`, string(out))

	out, err = json.Marshal(entity.DecimalArray(nil))
	require.NoError(t, err)
	assert.Equal(t, "null", string(out))
}

// Decimal solto tambem sai como numero, nao string. Sem isso o front receberia
// `"8.99"` onde espera `8.99`.
func TestDecimal_SaiComoNumero(t *testing.T) {
	type payload struct {
		Price decimal.Decimal `json:"price"`
	}

	out, err := json.Marshal(payload{Price: decimal.RequireFromString("8.99")})
	require.NoError(t, err)
	assert.JSONEq(t, `{"price":8.99}`, string(out))
}

// Campo opcional vazio sai **omitido**, nao null: as telas fazem
// `{...emptyStore, ...store}`, e um null sobrescreveria a string vazia do form,
// virando `<input value={null}>`.
func TestEntidade_CampoVazioEOmitido(t *testing.T) {
	out, err := json.Marshal(entity.Store{Name: "Loja", Status: "Ativa"})
	require.NoError(t, err)

	var body map[string]any
	require.NoError(t, json.Unmarshal(out, &body))

	assert.Contains(t, body, "name")
	assert.Contains(t, body, "status")
	assert.Contains(t, body, "created_date", "o timestamp usa o nome do contrato")
	assert.Contains(t, body, "updated_date")

	for _, campo := range []string{"erp_code", "city", "sales_area", "num_aisles"} {
		assert.NotContains(t, body, campo, "%s vazio tem que ser omitido, nao null", campo)
	}

	// Campos internos nunca vao para a resposta.
	for _, campo := range []string{"created_by", "updated_by", "deleted_at", "created_at", "updated_at"} {
		assert.NotContains(t, body, campo)
	}
}
