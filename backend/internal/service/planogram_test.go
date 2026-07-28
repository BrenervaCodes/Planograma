package service_test

import (
	"errors"
	"io"
	"testing"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/service"
)

type planogramFixture struct {
	svc       *service.PlanogramService
	repo      *fakeResourceRepo[entity.Planogram]
	stores    *fakeResourceRepo[entity.Store]
	equipment *fakeResourceRepo[entity.Equipment]
	loja      uuid.UUID
	equip     uuid.UUID
}

func newPlanogramFixture(t *testing.T) planogramFixture {
	t.Helper()

	repo := &fakeResourceRepo[entity.Planogram]{}
	stores := &fakeResourceRepo[entity.Store]{}
	equipment := &fakeResourceRepo[entity.Equipment]{}

	loja, equip := uuid.New(), uuid.New()
	stores.Allow(loja)
	equipment.Allow(equip)

	return planogramFixture{
		svc:  service.NewPlanogramService(repo, stores, equipment, zerolog.New(io.Discard)),
		repo: repo, stores: stores, equipment: equipment,
		loja: loja, equip: equip,
	}
}

func (f planogramFixture) valid() entity.Changes {
	return entity.Changes{
		"name":         "Bebidas - Padrao",
		"store_id":     f.loja,
		"equipment_id": f.equip,
	}
}

func TestPlanogram_Create(t *testing.T) {
	f := newPlanogramFixture(t)

	_, err := f.svc.Create(t.Context(), adminActor(), f.valid())
	require.NoError(t, err)
	assert.NotNil(t, f.repo.created)
}

// A FK do banco garante existencia, mas **nao** escopo: um store_id valido de uma
// loja que o ator nao alcanca passaria pela FK e criaria dado fora do escopo.
func TestPlanogram_LojaForaDoEscopo422(t *testing.T) {
	f := newPlanogramFixture(t)

	changes := f.valid()
	changes["store_id"] = uuid.New() // existe no banco, mas nao no escopo do ator

	_, err := f.svc.Create(t.Context(), adminActor(), changes)
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrUnprocessable))

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, "store_id", de.Details[0].Field)
	assert.Equal(t, "not_found", de.Details[0].Code)
	// Mesma mensagem para "nao existe" e "fora do escopo": diferenciar diria ao ator
	// que a loja existe, so nao e dele.
	assert.Contains(t, de.Details[0].Message, "fora do seu escopo")

	assert.Nil(t, f.repo.created, "nada pode ser gravado")
}

func TestPlanogram_EquipamentoForaDoEscopo422(t *testing.T) {
	f := newPlanogramFixture(t)

	changes := f.valid()
	changes["equipment_id"] = uuid.New()

	_, err := f.svc.Create(t.Context(), adminActor(), changes)
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, "equipment_id", de.Details[0].Field)
}

// Erro de infraestrutura na checagem sobe como erro, nao vira 422: um 422 diria ao
// cliente que a loja nao existe, quando na verdade o banco caiu.
func TestPlanogram_ErroNaChecagemDeEscopoSobe(t *testing.T) {
	f := newPlanogramFixture(t)
	f.stores.existsErr = errors.New("banco fora do ar")

	_, err := f.svc.Create(t.Context(), adminActor(), f.valid())
	require.Error(t, err)
	assert.False(t, errors.Is(err, derr.ErrUnprocessable))
	assert.Equal(t, derr.KindInternal, derr.KindOf(err))
}

func TestPlanogram_LayoutValido(t *testing.T) {
	f := newPlanogramFixture(t)

	changes := f.valid()
	changes["layout_data"] = entity.JSONObject{
		"bays": float64(2),
		"shelves": []any{
			map[string]any{"id": "s1", "height": float64(45), "products": []any{}},
			map[string]any{"id": "s2", "height": float64(50), "products": []any{}},
		},
	}

	_, err := f.svc.Create(t.Context(), adminActor(), changes)
	require.NoError(t, err)
}

// Layout vazio e valido: e o estado de um planograma recem-criado.
func TestPlanogram_LayoutVazioEValido(t *testing.T) {
	f := newPlanogramFixture(t)

	changes := f.valid()
	changes["layout_data"] = entity.JSONObject{}

	_, err := f.svc.Create(t.Context(), adminActor(), changes)
	require.NoError(t, err)
}

func TestPlanogram_BaysForaDaFaixa422(t *testing.T) {
	for _, bays := range []float64{0, -1, 7, 100} {
		f := newPlanogramFixture(t)
		changes := f.valid()
		changes["layout_data"] = entity.JSONObject{"bays": bays}

		_, err := f.svc.Create(t.Context(), adminActor(), changes)
		require.Error(t, err, "bays=%v", bays)

		var de *derr.Error
		require.True(t, errors.As(err, &de))
		assert.Equal(t, "layout_data.bays", de.Details[0].Field)
		assert.Equal(t, "out_of_range", de.Details[0].Code)
	}

	// 1 e 6 passam.
	for _, bays := range []float64{1, 6} {
		f := newPlanogramFixture(t)
		changes := f.valid()
		changes["layout_data"] = entity.JSONObject{"bays": bays}

		_, err := f.svc.Create(t.Context(), adminActor(), changes)
		assert.NoError(t, err, "bays=%v", bays)
	}
}

func TestPlanogram_ShapeDoLayoutInvalido422(t *testing.T) {
	tests := map[string]struct {
		layout entity.JSONObject
		field  string
	}{
		"bays nao numerico": {
			entity.JSONObject{"bays": "dois"}, "layout_data.bays"},
		"bays fracionario": {
			entity.JSONObject{"bays": float64(1.5)}, "layout_data.bays"},
		"shelves nao array": {
			entity.JSONObject{"shelves": "nao e array"}, "layout_data.shelves"},
		"prateleira nao objeto": {
			entity.JSONObject{"shelves": []any{"texto"}}, "layout_data.shelves[0]"},
		"prateleira sem id": {
			entity.JSONObject{"shelves": []any{map[string]any{"height": float64(45)}}},
			"layout_data.shelves[0].id"},
		"height nao numerico": {
			entity.JSONObject{"shelves": []any{map[string]any{"id": "s1", "height": "alto"}}},
			"layout_data.shelves[0].height"},
		"products nao array": {
			entity.JSONObject{"shelves": []any{map[string]any{"id": "s1", "products": "nao"}}},
			"layout_data.shelves[0].products"},
	}

	for nome, tt := range tests {
		t.Run(nome, func(t *testing.T) {
			f := newPlanogramFixture(t)
			changes := f.valid()
			changes["layout_data"] = tt.layout

			_, err := f.svc.Create(t.Context(), adminActor(), changes)
			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrUnprocessable))

			var de *derr.Error
			require.True(t, errors.As(err, &de))
			assert.Equal(t, tt.field, de.Details[0].Field)
			assert.Nil(t, f.repo.created)
		})
	}
}

// Regra fisica continua fora de escopo (§10): produto que nao cabe na prateleira,
// peso acima do limite e facing minimo **nao** sao validados. Sao decisoes de
// dominio ainda abertas.
func TestPlanogram_NaoValidaRegraFisica(t *testing.T) {
	f := newPlanogramFixture(t)

	changes := f.valid()
	changes["layout_data"] = entity.JSONObject{
		"bays": float64(1),
		"shelves": []any{
			map[string]any{
				"id": "s1", "height": float64(10),
				// Cem produtos numa prateleira de 10 cm: fisicamente absurdo, e aceito
				// de proposito.
				"products": make([]any, 100),
			},
		},
	}
	changes["total_products"] = int64(100)

	_, err := f.svc.Create(t.Context(), adminActor(), changes)
	assert.NoError(t, err, "regra fisica nao e validada nesta fase")
}

// total_products e space_utilization sao gravados como o front manda — o servidor
// nao recalcula (§F6).
func TestPlanogram_NaoRecalculaTotais(t *testing.T) {
	f := newPlanogramFixture(t)

	changes := f.valid()
	changes["total_products"] = int64(42)
	changes["space_utilization"] = dec("87.5")
	// O layout tem zero produtos, mas o total informado e 42.
	changes["layout_data"] = entity.JSONObject{"bays": float64(1), "shelves": []any{}}

	_, err := f.svc.Create(t.Context(), adminActor(), changes)
	require.NoError(t, err)

	assert.Equal(t, int64(42), f.repo.created["total_products"],
		"o valor informado vai para o banco como veio")

	gravado, ok := f.repo.created["space_utilization"].(decimal.Decimal)
	require.True(t, ok)
	assert.True(t, dec("87.5").Equal(gravado), "sem recalculo: 87.5 entrou e 87.5 foi gravado")
}

func TestPlanogram_TotaisNegativos422(t *testing.T) {
	f := newPlanogramFixture(t)

	changes := f.valid()
	changes["total_products"] = int64(-1)

	_, err := f.svc.Create(t.Context(), adminActor(), changes)
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrUnprocessable))
}

// O PATCH que nao toca nas FKs nao paga a checagem de escopo delas.
func TestPlanogram_PatchSemFKNaoChecaEscopo(t *testing.T) {
	f := newPlanogramFixture(t)
	f.repo.current = &entity.Planogram{Name: "Antigo"}
	// Nenhum id permitido: se a checagem rodasse, falharia.
	f.stores.exists = map[uuid.UUID]struct{}{uuid.New(): {}}

	_, err := f.svc.Update(t.Context(), adminActor(), uuid.New(), entity.Changes{
		"name": "Renomeado",
	})
	require.NoError(t, err)
	assert.NotNil(t, f.repo.updated)
}

// Trocar a loja num PATCH **e** checado.
func TestPlanogram_PatchTrocandoLojaChecaEscopo(t *testing.T) {
	f := newPlanogramFixture(t)
	f.repo.current = &entity.Planogram{Name: "Antigo"}

	_, err := f.svc.Update(t.Context(), adminActor(), uuid.New(), entity.Changes{
		"store_id": uuid.New(),
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrUnprocessable))
	assert.Nil(t, f.repo.updated)
}
