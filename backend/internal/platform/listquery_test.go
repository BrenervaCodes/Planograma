package platform_test

import (
	"errors"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/platform"
)

func query(t *testing.T, raw string) url.Values {
	t.Helper()
	v, err := url.ParseQuery(raw)
	require.NoError(t, err)
	return v
}

func TestParseListQuery_DefaultQuandoVazio(t *testing.T) {
	q, err := platform.ParseListQuery(query(t, ""), entity.ProductSpec)
	require.NoError(t, err)

	assert.Equal(t, platform.DefaultListLimit, q.Limit)
	require.Len(t, q.Order, 1)
	assert.Equal(t, "created_at", q.Order[0].Column, "created_date mapeia para a coluna real")
	assert.True(t, q.Order[0].Desc)
	assert.Empty(t, q.Search)
	assert.Empty(t, q.Filters)
}

func TestParseListQuery_OrderAscEDesc(t *testing.T) {
	asc, err := platform.ParseListQuery(query(t, "order=monthly_sales"), entity.ProductSpec)
	require.NoError(t, err)
	require.Len(t, asc.Order, 1)
	assert.Equal(t, "monthly_sales", asc.Order[0].Column)
	assert.False(t, asc.Order[0].Desc)

	desc, err := platform.ParseListQuery(query(t, "order=-monthly_sales"), entity.ProductSpec)
	require.NoError(t, err)
	require.Len(t, desc.Order, 1)
	assert.True(t, desc.Order[0].Desc)

	// A coluna e NUMERIC, entao o banco ordena numericamente — nao
	// lexicograficamente, como o localeCompare do base44Client fazia.
	assert.Contains(t, desc.OrderSQL(), `"monthly_sales" DESC`)
}

// Criterio de aceite da F4: `order=;drop` -> 400.
//
// Sem a whitelist, `order` seria concatenado no SQL e viraria injecao — nao existe
// forma de parametrizar ORDER BY.
func TestParseListQuery_OrderForaDaWhitelist400(t *testing.T) {
	maliciosos := []string{
		";drop",
		"; DROP TABLE products;--",
		"id) --",
		"password_hash",
		"created_at",     // e o nome da coluna, nao o do contrato
		"1",              // ordinal
		"random()",       // funcao
		"name; SELECT 1", // stacked
	}

	for _, raw := range maliciosos {
		t.Run(raw, func(t *testing.T) {
			_, err := platform.ParseListQuery(query(t, "order="+url.QueryEscape(raw)), entity.ProductSpec)

			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrValidation))

			var de *derr.Error
			require.True(t, errors.As(err, &de))
			require.NotEmpty(t, de.Details)
			assert.Equal(t, "order", de.Details[0].Field)
			assert.Equal(t, "not_sortable", de.Details[0].Code)
		})
	}
}

func TestParseListQuery_OrderComVariosCampos(t *testing.T) {
	q, err := platform.ParseListQuery(query(t, "order=status,-created_date"), entity.ProductSpec)
	require.NoError(t, err)

	require.Len(t, q.Order, 2)
	assert.Equal(t, "status", q.Order[0].Column)
	assert.False(t, q.Order[0].Desc)
	assert.Equal(t, "created_at", q.Order[1].Column)
	assert.True(t, q.Order[1].Desc)

	assert.Equal(t, `"status" ASC, "created_at" DESC`, q.OrderSQL())
}

func TestParseListQuery_Limit(t *testing.T) {
	tests := []struct {
		raw     string
		want    int
		wantErr bool
	}{
		{"limit=1", 1, false},
		{"limit=100", 100, false},
		{"limit=1000", 1000, false},
		{"limit=1001", 0, true},
		{"limit=0", 0, true},
		{"limit=-5", 0, true},
		{"limit=abc", 0, true},
		{"limit=", platform.DefaultListLimit, false},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			q, err := platform.ParseListQuery(query(t, tt.raw), entity.ProductSpec)
			if tt.wantErr {
				require.Error(t, err)
				assert.True(t, errors.Is(err, derr.ErrValidation))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, q.Limit)
		})
	}
}

func TestParseListQuery_FiltrosEBusca(t *testing.T) {
	q, err := platform.ParseListQuery(
		query(t, "q=refrigerante&status=Ativo&category=Bebidas&inventado=x"), entity.ProductSpec)
	require.NoError(t, err)

	assert.Equal(t, "refrigerante", q.Search)
	assert.Equal(t, "Ativo", q.Filters["status"])
	assert.Equal(t, "Bebidas", q.Filters["category"])

	// Parametro desconhecido e ignorado, nao erro: e o comportamento esperado de
	// query string, e quebrar aqui atrapalharia qualquer cliente que adiciona
	// parametro de telemetria.
	assert.Len(t, q.Filters, 2)
}

// Cada entidade tem a propria whitelist: `monthly_sales` nao existe em lojas.
func TestParseListQuery_WhitelistEPorEntidade(t *testing.T) {
	_, err := platform.ParseListQuery(query(t, "order=-monthly_sales"), entity.StoreSpec)
	require.Error(t, err)

	_, err = platform.ParseListQuery(query(t, "order=-monthly_sales"), entity.ProductSpec)
	require.NoError(t, err)

	_, err = platform.ParseListQuery(query(t, "order=-num_aisles"), entity.StoreSpec)
	require.NoError(t, err)

	_, err = platform.ParseListQuery(query(t, "order=-num_aisles"), entity.ProductSpec)
	require.Error(t, err)
}

// Toda coluna citada em Sortable, Filters e Search tem que existir de fato. Um typo
// aqui seria erro de SQL em producao, na primeira vez que alguem ordenasse ou
// buscasse por aquele campo.
func TestSortableApontaColunasReais(t *testing.T) {
	specs := map[string]entity.Spec{
		"stores":    entity.StoreSpec,
		"equipment": entity.EquipmentSpec,
		"products":  entity.ProductSpec,
	}

	for name, spec := range specs {
		t.Run(name, func(t *testing.T) {
			colunasDeCampo := make(map[string]struct{}, len(spec.Fields))
			for _, f := range spec.Fields {
				colunasDeCampo[f.Column] = struct{}{}
			}
			// Colunas gerenciadas pelo servidor, que nao aparecem em Fields.
			for _, c := range []string{"created_at", "updated_at", "id", "version"} {
				colunasDeCampo[c] = struct{}{}
			}

			for apiName, column := range spec.Sortable {
				_, ok := colunasDeCampo[column]
				assert.True(t, ok, "order=%s aponta para a coluna %q, que nao existe no spec", apiName, column)
			}
			for param, column := range spec.Filters {
				_, ok := colunasDeCampo[column]
				assert.True(t, ok, "filtro %s aponta para a coluna %q, que nao existe no spec", param, column)
			}
			for _, column := range spec.Search {
				_, ok := colunasDeCampo[column]
				assert.True(t, ok, "busca inclui a coluna %q, que nao existe no spec", column)
			}
		})
	}
}

// Toda entidade tem a mensagem de 404 com a concordancia certa: "loja nao
// encontrada", nao "loja nao encontrado".
func TestSpec_MensagemDeNotFoundPreenchida(t *testing.T) {
	for name, spec := range map[string]entity.Spec{
		"stores":    entity.StoreSpec,
		"equipment": entity.EquipmentSpec,
		"products":  entity.ProductSpec,
	} {
		assert.NotEmpty(t, spec.NotFound, "%s sem mensagem de 404", name)
		assert.NotEmpty(t, spec.Name, "%s sem nome", name)
		assert.NotEmpty(t, spec.Table, "%s sem tabela", name)
		assert.NotEmpty(t, spec.DefaultOrder, "%s sem ordenacao default", name)
		assert.NotEmpty(t, spec.Required, "%s sem campos obrigatorios", name)
	}
}
