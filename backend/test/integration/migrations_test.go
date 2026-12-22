//go:build integration

package integration_test

import (
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/testsupport/pgtest"
)

// Tabelas que as migrations tem que criar. Lista explicita de proposito: se uma
// migration futura deixar de criar alguma, o teste falha em vez de a suite passar
// contra um banco pela metade.
var tabelasEsperadas = []string{
	"approvals", "assortment", "auth_challenges", "categories", "clusters", "companies",
	"executions", "fixtures", "images", "imports", "memberships", "notifications",
	"planogram_draft_counters", "planogram_stores", "planograms", "product_image_links", "products", "projects",
	"publications", "sessions", "store_clusters", "store_fixtures", "stores", "users",
}

// As migrations nunca foram executadas por nenhum teste antes desta fase: ate
// aqui, o unico jeito de descobrir SQL invalido era rodar `make migrate` na mao.
//
// O caminho completo — sobe num banco vazio, desce tudo, sobe de novo — e o que
// pega migration com `Down` incompleto e dependencia de ordem entre arquivos.
//
// Roda num banco **descartavel**, nao no compartilhado da suite: derrubar todas
// as tabelas no banco dos outros testes os quebraria conforme a ordem de execucao.
func TestMigrations_SobemDescemESobemDeNovo(t *testing.T) {
	db := pgtest.Scratch(t, "migrations")

	dir, err := pgtest.MigrationsPath()
	require.NoError(t, err)

	goose.SetLogger(goose.NopLogger())
	require.NoError(t, goose.SetDialect("postgres"))

	require.Empty(t, pgtest.TablesOf(t, db), "o banco descartavel tem que comecar vazio")

	// Sobe num banco vazio: e aqui que SQL invalido aparece.
	require.NoError(t, goose.Up(db, dir), "aplicar as migrations num banco vazio")

	presentes := pgtest.TablesOf(t, db)
	for _, tabela := range tabelasEsperadas {
		assert.Contains(t, presentes, tabela, "a migration que cria %q nao aplicou", tabela)
	}

	versao, err := goose.GetDBVersion(db)
	require.NoError(t, err)
	assert.Equal(t, ultimaMigration(t), versao,
		"o banco ficou na versao %d e a ultima migration em disco e a %d", versao, ultimaMigration(t))

	// Desce tudo. Um `-- +goose Down` incompleto deixa tabela para tras.
	require.NoError(t, goose.DownTo(db, dir, 0), "reverter todas as migrations")

	for _, tabela := range tabelasEsperadas {
		assert.NotContains(t, pgtest.TablesOf(t, db), tabela,
			"a tabela %q sobreviveu ao down: o Down da migration esta incompleto", tabela)
	}

	// Sobe de novo: prova que as migrations sao idempotentes no ciclo, e nao
	// dependem de resto de estado da primeira aplicacao.
	require.NoError(t, goose.Up(db, dir), "reaplicar as migrations")

	novamente := pgtest.TablesOf(t, db)
	for _, tabela := range tabelasEsperadas {
		assert.Contains(t, novamente, tabela, "a tabela %q nao voltou no segundo up", tabela)
	}
}

// A extensao citext tem que estar instalada: a coluna de e-mail depende dela, e a
// migration 0001 falha sem ela — em banco novo, e so no primeiro deploy.
func TestMigrations_DependemDeCitext(t *testing.T) {
	db := pgtest.Scratch(t, "citext")

	var instalada bool
	require.NoError(t, db.QueryRow(
		`SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'citext')`,
	).Scan(&instalada))
	assert.True(t, instalada, "db/init/01_extensions.sql precisa ter rodado no banco")
}

// ultimaMigration devolve a versao do ultimo arquivo em db/migrations.
func ultimaMigration(t *testing.T) int64 {
	t.Helper()

	dir, err := pgtest.MigrationsPath()
	require.NoError(t, err)

	migrations, err := goose.CollectMigrations(dir, 0, goose.MaxVersion)
	require.NoError(t, err)
	require.NotEmpty(t, migrations)

	return migrations[len(migrations)-1].Version
}
