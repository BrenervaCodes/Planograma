package platform_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/platform"
)

func changesFrom(t *testing.T, body string, spec entity.Spec, partial bool) (entity.Changes, error) {
	t.Helper()

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(body), &raw))
	return platform.BuildChanges(raw, spec, partial)
}

// Criterio de aceite da F4: `PATCH {"price": null}` limpa o preco.
//
// E a diferenca entre PATCH de verdade e "PUT disfarcado": `null` explicito apaga,
// chave ausente nao mexe.
func TestBuildChanges_NullApagaOCampo(t *testing.T) {
	changes, err := changesFrom(t, `{"price": null}`, entity.ProductSpec, true)
	require.NoError(t, err)

	require.Contains(t, changes, "price", "a coluna tem que entrar no UPDATE")
	assert.Nil(t, changes["price"], "com valor nil, que vira NULL")
	assert.Len(t, changes, 1)
}

func TestBuildChanges_ChaveAusenteNaoMexe(t *testing.T) {
	changes, err := changesFrom(t, `{"price": 9.9}`, entity.ProductSpec, true)
	require.NoError(t, err)

	assert.Len(t, changes, 1)
	assert.NotContains(t, changes, "cost", "cost nao veio no corpo, entao nao pode entrar no UPDATE")
	assert.NotContains(t, changes, "description")
}

// As telas mandam `""` para campo numerico em branco, porque a conversao no front e
// guardada (`if (data[key]) data[key] = Number(...)`). Recusar isso com 400
// quebraria todo save com um opcional vazio.
func TestBuildChanges_StringVaziaViraNull(t *testing.T) {
	body := `{"sales_area": "", "num_aisles": "", "city": "", "erp_code": ""}`

	changes, err := changesFrom(t, body, entity.StoreSpec, true)
	require.NoError(t, err)

	for _, col := range []string{"sales_area", "num_aisles", "city", "erp_code"} {
		require.Contains(t, changes, col)
		assert.Nil(t, changes[col], "%s vazio tem que virar NULL", col)
	}
}

// O corpo real que Stores.jsx manda ao salvar uma loja com opcionais em branco.
func TestBuildChanges_CorpoRealDoFrontend(t *testing.T) {
	body := `{"name":"Loja Nova","erp_code":"","address":"","city":"","state":"",
	          "region":"","cluster":"","store_type":"","sales_area":"","num_aisles":"",
	          "status":"Ativa"}`

	changes, err := changesFrom(t, body, entity.StoreSpec, false)
	require.NoError(t, err, "o payload das telas atuais tem que ser aceito no POST")

	assert.Equal(t, "Loja Nova", changes["name"])
	assert.Equal(t, "Ativa", changes["status"])
	assert.Nil(t, changes["sales_area"])
}

func TestBuildChanges_NumeroComoNumeroEComoString(t *testing.T) {
	changes, err := changesFrom(t, `{"price": 8.99, "cost": "4.50", "min_facing": 2}`,
		entity.ProductSpec, true)
	require.NoError(t, err)

	assert.True(t, decimal.RequireFromString("8.99").Equal(changes["price"].(decimal.Decimal)))
	assert.True(t, decimal.RequireFromString("4.50").Equal(changes["cost"].(decimal.Decimal)))
	assert.Equal(t, int64(2), changes["min_facing"])
}

// Campo desconhecido e erro, nao silencio: um typo (`descripton`) seria gravado
// como "nao mudou nada" e ninguem descobriria.
func TestBuildChanges_CampoDesconhecido400(t *testing.T) {
	for _, body := range []string{
		`{"descripton": "typo"}`,
		`{"price": 1, "inventado": true}`,
		// Campos gerenciados pelo servidor nao sao gravaveis pela API.
		`{"version": 99}`,
		`{"created_date": "2020-01-01T00:00:00Z"}`,
		`{"created_by": "00000000-0000-0000-0000-000000000000"}`,
		`{"id": "00000000-0000-0000-0000-000000000000"}`,
	} {
		t.Run(body, func(t *testing.T) {
			_, err := changesFrom(t, body, entity.ProductSpec, true)
			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrValidation))

			var de *derr.Error
			require.True(t, errors.As(err, &de))
			require.NotEmpty(t, de.Details)
			assert.Equal(t, "unknown_field", de.Details[0].Code)
		})
	}
}

func TestBuildChanges_TipoInvalido400(t *testing.T) {
	tests := map[string]string{
		"texto onde espera numero":      `{"price": "nao-e-numero"}`,
		"objeto onde espera numero":     `{"price": {"a":1}}`,
		"decimal onde espera inteiro":   `{"min_facing": 2.5}`,
		"numero onde espera texto":      `{"description": 123}`,
		"array onde espera texto":       `{"description": ["a"]}`,
		"bool onde espera numero":       `{"price": true}`,
		"csv invalido em shelf_heights": `{"shelf_heights": "45,abc"}`,
	}

	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			spec := entity.ProductSpec
			if strings.Contains(body, "shelf_heights") {
				spec = entity.EquipmentSpec
			}
			_, err := changesFrom(t, body, spec, true)
			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrValidation))
		})
	}
}

// Campo NOT NULL nao aceita null: melhor 400 aqui do que a constraint do banco
// virando 500.
func TestBuildChanges_NotNullRecusaNull(t *testing.T) {
	_, err := changesFrom(t, `{"description": null}`, entity.ProductSpec, true)
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	require.NotEmpty(t, de.Details)
	assert.Equal(t, "description", de.Details[0].Field)
	assert.Equal(t, "not_nullable", de.Details[0].Code)
}

func TestBuildChanges_ObrigatoriosNoPost(t *testing.T) {
	_, err := changesFrom(t, `{"name": "Sem tipo"}`, entity.EquipmentSpec, false)
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))

	faltando := map[string]bool{}
	for _, d := range de.Details {
		if d.Code == "required" {
			faltando[d.Field] = true
		}
	}
	for _, f := range []string{"equipment_type", "height", "width", "num_shelves"} {
		assert.True(t, faltando[f], "%s deveria ser cobrado como obrigatorio", f)
	}

	// No PATCH os mesmos campos podem faltar.
	_, err = changesFrom(t, `{"name": "So o nome"}`, entity.EquipmentSpec, true)
	assert.NoError(t, err)
}

func TestBuildChanges_PatchVazio400(t *testing.T) {
	_, err := changesFrom(t, `{}`, entity.ProductSpec, true)
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrValidation))
}

func TestBuildChanges_LimiteDeTamanho(t *testing.T) {
	longo := strings.Repeat("a", 301)

	_, err := changesFrom(t, `{"description": "`+longo+`"}`, entity.ProductSpec, true)
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, "description", de.Details[0].Field)

	// 300 exatos passam.
	_, err = changesFrom(t, `{"description": "`+strings.Repeat("a", 300)+`"}`, entity.ProductSpec, true)
	assert.NoError(t, err)
}

func TestBuildChanges_AcumulaTodosOsErros(t *testing.T) {
	body := `{"price": "abc", "min_facing": 1.5, "inventado": 1, "description": null}`

	_, err := changesFrom(t, body, entity.ProductSpec, true)
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	assert.Len(t, de.Details, 4, "os quatro problemas tem que aparecer de uma vez")

	// Ordenado por campo, para a resposta ser deterministica.
	campos := make([]string, 0, len(de.Details))
	for _, d := range de.Details {
		campos = append(campos, d.Field)
	}
	assert.Equal(t, []string{"description", "inventado", "min_facing", "price"}, campos)
}

func TestBuildChanges_ShelfHeights(t *testing.T) {
	// Formato canonico: array.
	changes, err := changesFrom(t, `{"shelf_heights": [45, 45.5, 50]}`, entity.EquipmentSpec, true)
	require.NoError(t, err)
	arr, ok := changes["shelf_heights"].(entity.DecimalArray)
	require.True(t, ok)
	require.Len(t, arr, 3)
	assert.True(t, decimal.RequireFromString("45.5").Equal(arr[1]))

	// Formato legado das telas: CSV.
	changes, err = changesFrom(t, `{"shelf_heights": "45,45,45,45"}`, entity.EquipmentSpec, true)
	require.NoError(t, err)
	arr, ok = changes["shelf_heights"].(entity.DecimalArray)
	require.True(t, ok)
	assert.Len(t, arr, 4)

	// Vazio vira NULL.
	changes, err = changesFrom(t, `{"shelf_heights": ""}`, entity.EquipmentSpec, true)
	require.NoError(t, err)
	assert.Nil(t, changes["shelf_heights"])
}

func TestBuildChanges_TrimEmTexto(t *testing.T) {
	changes, err := changesFrom(t, `{"description": "  Refrigerante  "}`, entity.ProductSpec, true)
	require.NoError(t, err)
	assert.Equal(t, "Refrigerante", changes["description"])
}
