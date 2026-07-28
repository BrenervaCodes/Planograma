package postgres_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormpg "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/repository/postgres"
)

// dryRunDB monta um *gorm.DB que **gera** SQL sem executar nada e sem precisar de
// um Postgres no ar. E o que permite afirmar que o escopo virou clausula WHERE de
// verdade, e nao filtro em memoria.
func dryRunDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(
		gormpg.New(gormpg.Config{DSN: "postgres://x:x@127.0.0.1:1/x?sslmode=disable"}),
		// SkipDefaultTransaction: sem isso o GORM abre transacao para escrita, e
		// abrir transacao exige conexao de verdade — o mesmo valor que db.go usa.
		&gorm.Config{DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true},
	)
	require.NoError(t, err)
	return db
}

// sqlFor devolve o SQL que a query escopada produziria.
func sqlFor(t *testing.T, actor authz.Actor) string {
	t.Helper()

	db := dryRunDB(t)
	var out []map[string]any

	stmt := postgres.ScopeStores(db.Table("planograms"), actor, "store_id").
		Where("deleted_at IS NULL").
		Find(&out).Statement

	return db.Explain(stmt.SQL.String(), stmt.Vars...)
}

func TestScopeStores_AdminNaoEFiltrado(t *testing.T) {
	got := sqlFor(t, authz.Actor{Role: authz.RoleAdmin, ScopeAllStores: false})

	assert.NotContains(t, got, "store_id IN")
	assert.NotContains(t, got, "1 = 0")
	assert.Contains(t, got, "deleted_at IS NULL", "os outros filtros continuam valendo")
}

func TestScopeStores_EscopoTotalNaoEFiltrado(t *testing.T) {
	got := sqlFor(t, authz.Actor{Role: authz.RoleViewer, ScopeAllStores: true})

	assert.NotContains(t, got, "store_id IN")
	assert.NotContains(t, got, "1 = 0")
}

// A regra que mais importa: escopo por loja vira `IN (...)` **no SQL**. Se algum
// dia isso virar filtro em memoria, este teste quebra.
func TestScopeStores_FiltraNoBanco(t *testing.T) {
	lojaA, lojaB := uuid.New(), uuid.New()

	got := sqlFor(t, authz.Actor{
		Role:           authz.RoleEditor,
		ScopeAllStores: false,
		StoreIDs:       []uuid.UUID{lojaA, lojaB},
	})

	assert.Contains(t, got, "store_id IN")
	assert.Contains(t, got, lojaA.String())
	assert.Contains(t, got, lojaB.String())
	assert.NotContains(t, got, "1 = 0")
}

// Ator sem escopo total e sem loja nenhuma recebe `1 = 0`: lista vazia.
//
// Devolver a query sem filtro aqui seria o pior resultado possivel — daria acesso
// a tudo justamente a quem nao tem acesso a nada.
func TestScopeStores_SemLojaDevolveListaVazia(t *testing.T) {
	got := sqlFor(t, authz.Actor{Role: authz.RoleEditor, ScopeAllStores: false, StoreIDs: nil})

	assert.Contains(t, got, "1 = 0")
	assert.NotContains(t, got, "store_id IN")
}

func TestScopeStores_UsaAColunaPedida(t *testing.T) {
	loja := uuid.New()
	db := dryRunDB(t)
	var out []map[string]any

	actor := authz.Actor{Role: authz.RoleEditor, StoreIDs: []uuid.UUID{loja}}
	stmt := postgres.ScopeStores(db.Table("stores"), actor, "id").Find(&out).Statement

	assert.Contains(t, stmt.SQL.String(), "id IN")
	assert.NotContains(t, stmt.SQL.String(), "store_id IN")
}
