package service_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/google/uuid"

	"github.com/rs/zerolog"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/service"
)

// As invariantes sao exercitadas pelo service, com um repository que so grava o que
// recebe: o que interessa aqui e o 422 acontecer **antes** de qualquer escrita.
type fakeResourceRepo[T any] struct {
	current  *T
	created  entity.Changes
	updated  entity.Changes
	getErr   error
	deleteOK bool

	// exists controla o ExistsInScope. Vazio = aceita qualquer id.
	exists    map[uuid.UUID]struct{}
	existsErr error
}

func (f *fakeResourceRepo[T]) List(_ context.Context, _ authz.Actor, _ entity.ListQuery) ([]T, error) {
	return nil, nil
}

func (f *fakeResourceRepo[T]) Get(_ context.Context, _ authz.Actor, _ uuid.UUID) (*T, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.current, nil
}

func (f *fakeResourceRepo[T]) Create(_ context.Context, _ authz.Actor, changes entity.Changes) (*T, error) {
	f.created = changes
	return f.current, nil
}

func (f *fakeResourceRepo[T]) Update(_ context.Context, _ authz.Actor, _ uuid.UUID, changes entity.Changes) (*T, error) {
	f.updated = changes
	return f.current, nil
}

func (f *fakeResourceRepo[T]) Delete(_ context.Context, _ authz.Actor, _ uuid.UUID) error {
	f.deleteOK = true
	return nil
}

func (f *fakeResourceRepo[T]) ExistsInScope(_ context.Context, _ authz.Actor, id uuid.UUID) (bool, error) {
	if f.existsErr != nil {
		return false, f.existsErr
	}
	if len(f.exists) == 0 {
		// Sem cenario montado, o dublê aceita qualquer id: os testes que se importam
		// com escopo declaram os ids em `exists`.
		return true, nil
	}
	_, ok := f.exists[id]
	return ok, nil
}

// Allow registra um id como existente e dentro do escopo.
func (f *fakeResourceRepo[T]) Allow(id uuid.UUID) {
	if f.exists == nil {
		f.exists = map[uuid.UUID]struct{}{}
	}
	f.exists[id] = struct{}{}
}

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func adminActor() authz.Actor {
	return authz.Actor{UserID: uuid.New(), Role: authz.RoleAdmin, ScopeAllStores: true}
}

func newID() uuid.UUID { return uuid.New() }

func newEquipmentSvc(t *testing.T, current *entity.Equipment) (*service.EquipmentService, *fakeResourceRepo[entity.Equipment]) {
	t.Helper()
	repo := &fakeResourceRepo[entity.Equipment]{current: current}
	return service.NewEquipmentService(repo, zerolog.New(io.Discard)), repo
}

func newProductSvc(t *testing.T, current *entity.Product) (*service.ProductService, *fakeResourceRepo[entity.Product]) {
	t.Helper()
	repo := &fakeResourceRepo[entity.Product]{current: current}
	return service.NewProductService(repo, zerolog.New(io.Discard)), repo
}

func TestEquipmentInvariant_DimensaoZerada422(t *testing.T) {
	for _, campo := range []string{"height", "width"} {
		t.Run(campo, func(t *testing.T) {
			svc, repo := newEquipmentSvc(t, nil)

			changes := entity.Changes{
				"name": "Gondola", "equipment_type": "Gondola",
				"height": dec("180"), "width": dec("120"), "num_shelves": int64(4),
			}
			changes[campo] = dec("0")

			_, err := svc.Create(t.Context(), adminActor(), changes)
			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrUnprocessable), "invariante de negocio e 422")

			var de *derr.Error
			require.True(t, errors.As(err, &de))
			assert.Equal(t, campo, de.Details[0].Field)
			assert.Equal(t, "not_positive", de.Details[0].Code)

			assert.Nil(t, repo.created, "nada pode ser gravado quando a invariante falha")
		})
	}
}

func TestEquipmentInvariant_NumShelvesForaDaFaixa422(t *testing.T) {
	for _, n := range []int64{0, -1, 31, 1000} {
		svc, _ := newEquipmentSvc(t, nil)
		_, err := svc.Create(t.Context(), adminActor(), entity.Changes{
			"name": "G", "equipment_type": "Gondola",
			"height": dec("180"), "width": dec("120"), "num_shelves": n,
		})
		require.Error(t, err, "num_shelves=%d", n)
		assert.True(t, errors.Is(err, derr.ErrUnprocessable))
	}

	// Dentro da faixa passa.
	svc, repo := newEquipmentSvc(t, nil)
	_, err := svc.Create(t.Context(), adminActor(), entity.Changes{
		"name": "G", "equipment_type": "Gondola",
		"height": dec("180"), "width": dec("120"), "num_shelves": int64(4),
	})
	require.NoError(t, err)
	assert.NotNil(t, repo.created)
}

// shelf_heights precisa ter uma altura por prateleira. Nao e regra fisica (essas
// ficam fora de escopo): e coerencia entre dois campos do mesmo registro.
func TestEquipmentInvariant_ShelfHeightsBateComNumShelves(t *testing.T) {
	svc, _ := newEquipmentSvc(t, nil)

	_, err := svc.Create(t.Context(), adminActor(), entity.Changes{
		"name": "G", "equipment_type": "Gondola",
		"height": dec("180"), "width": dec("120"), "num_shelves": int64(4),
		"shelf_heights": entity.DecimalArray{dec("45"), dec("45")},
	})
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, "shelf_heights", de.Details[0].Field)
	assert.Equal(t, "length_mismatch", de.Details[0].Code)

	// Com a quantidade certa, passa.
	svc, repo := newEquipmentSvc(t, nil)
	_, err = svc.Create(t.Context(), adminActor(), entity.Changes{
		"name": "G", "equipment_type": "Gondola",
		"height": dec("180"), "width": dec("120"), "num_shelves": int64(2),
		"shelf_heights": entity.DecimalArray{dec("45"), dec("45")},
	})
	require.NoError(t, err)
	assert.NotNil(t, repo.created)
}

// Um PATCH que muda so shelf_heights e validado contra o num_shelves **gravado**.
func TestEquipmentInvariant_PatchUsaOEstadoAtual(t *testing.T) {
	atual := &entity.Equipment{NumShelves: 4, Height: dec("180"), Width: dec("120")}
	svc, _ := newEquipmentSvc(t, atual)

	_, err := svc.Update(t.Context(), adminActor(), newID(), entity.Changes{
		"shelf_heights": entity.DecimalArray{dec("45"), dec("45")},
	})
	require.Error(t, err, "2 alturas contra 4 prateleiras gravadas")

	svc, repo := newEquipmentSvc(t, atual)
	_, err = svc.Update(t.Context(), adminActor(), newID(), entity.Changes{
		"shelf_heights": entity.DecimalArray{dec("45"), dec("45"), dec("45"), dec("45")},
	})
	require.NoError(t, err)
	assert.NotNil(t, repo.updated)
}

func TestProductInvariant_MinMaiorQueMax422(t *testing.T) {
	pares := []struct{ min, max string }{
		{"min_facing", "max_facing"},
		{"min_stock", "max_stock"},
	}

	for _, par := range pares {
		t.Run(par.min, func(t *testing.T) {
			svc, repo := newProductSvc(t, nil)

			_, err := svc.Create(t.Context(), adminActor(), entity.Changes{
				"description": "Produto",
				par.min:       int64(10),
				par.max:       int64(2),
			})
			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrUnprocessable))

			var de *derr.Error
			require.True(t, errors.As(err, &de))
			assert.Equal(t, par.min, de.Details[0].Field)
			assert.Equal(t, "greater_than_max", de.Details[0].Code)
			assert.Nil(t, repo.created)
		})
	}
}

// PATCH que muda so o minimo e comparado com o maximo **gravado**.
func TestProductInvariant_PatchComparaComOGravado(t *testing.T) {
	dois := 2
	atual := &entity.Product{MaxFacing: &dois}

	svc, _ := newProductSvc(t, atual)
	_, err := svc.Update(t.Context(), adminActor(), newID(), entity.Changes{"min_facing": int64(10)})
	require.Error(t, err, "10 contra o max_facing 2 que esta gravado")

	svc, repo := newProductSvc(t, atual)
	_, err = svc.Update(t.Context(), adminActor(), newID(), entity.Changes{"min_facing": int64(1)})
	require.NoError(t, err)
	assert.NotNil(t, repo.updated)
}

// Apagar um dos dois com null explicito desfaz o par: nao ha o que comparar.
func TestProductInvariant_NullDesfazOPar(t *testing.T) {
	dez := 10
	atual := &entity.Product{MinFacing: &dez}

	svc, repo := newProductSvc(t, atual)
	_, err := svc.Update(t.Context(), adminActor(), newID(), entity.Changes{
		"min_facing": nil,
		"max_facing": int64(2),
	})
	require.NoError(t, err, "com min_facing apagado, nao existe par para violar")
	assert.NotNil(t, repo.updated)
}

func TestProductInvariant_NegativoNaoPassa422(t *testing.T) {
	campos := []string{"price", "cost", "weight", "height", "monthly_sales"}
	for _, campo := range campos {
		t.Run(campo, func(t *testing.T) {
			svc, _ := newProductSvc(t, nil)
			_, err := svc.Create(t.Context(), adminActor(), entity.Changes{
				"description": "Produto", campo: dec("-1"),
			})
			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrUnprocessable))
		})
	}

	inteiros := []string{"min_facing", "min_stock"}
	for _, campo := range inteiros {
		t.Run(campo, func(t *testing.T) {
			svc, _ := newProductSvc(t, nil)
			_, err := svc.Create(t.Context(), adminActor(), entity.Changes{
				"description": "Produto", campo: int64(-1),
			})
			require.Error(t, err)
		})
	}
}

// Preco zero e valido (produto em promocao, brinde): a regra e "nao negativo", nao
// "positivo".
func TestProductInvariant_ZeroEValido(t *testing.T) {
	svc, repo := newProductSvc(t, nil)

	_, err := svc.Create(t.Context(), adminActor(), entity.Changes{
		"description": "Brinde", "price": dec("0"),
	})
	require.NoError(t, err)
	assert.NotNil(t, repo.created)
}

func TestStoreInvariant_NegativoNaoPassa(t *testing.T) {
	repo := &fakeResourceRepo[entity.Store]{}
	svc := service.NewStoreService(repo, zerolog.New(io.Discard))

	_, err := svc.Create(t.Context(), adminActor(), entity.Changes{
		"name": "Loja", "sales_area": dec("-10"),
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrUnprocessable))
	assert.Nil(t, repo.created)
}

// O Update carrega o estado atual antes de validar. Se o recurso nao existe (ou esta
// fora do escopo), a resposta e 404 e nenhuma escrita acontece.
func TestUpdate_InexistenteDa404AntesDeGravar(t *testing.T) {
	repo := &fakeResourceRepo[entity.Store]{getErr: derr.NotFound("loja nao encontrada")}
	svc := service.NewStoreService(repo, zerolog.New(io.Discard))

	_, err := svc.Update(t.Context(), adminActor(), newID(), entity.Changes{"name": "X"})
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrNotFound))
	assert.Nil(t, repo.updated)
}
