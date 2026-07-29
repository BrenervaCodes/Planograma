//go:build integration

// Package integration_test roda contra o Postgres real do compose.
//
// O que mora aqui e o que fake e DryRun **nao** conseguem provar: se o SQL das
// migrations aplica, se `citext` faz o e-mail ignorar caixa, se `numeric` volta
// sem perder casas, se `numeric[]` faz round-trip, se o `FOR UPDATE` do delete
// conta dependencia. Na F4 dois bugs passaram por todos os testes de shape e so
// apareceram no primeiro curl — estes testes existem para aquela classe.
package integration_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/repository/postgres"
	"planograma/backend/internal/testsupport/pgtest"
)

// citext e o motivo de o login nao diferenciar caixa. Sem a extensao, `Ana@` e
// `ana@` seriam dois usuarios e o mesmo e-mail poderia se cadastrar duas vezes.
func TestCitext_EmailIgnoraCaixa(t *testing.T) {
	db := pgtest.Reset(t)

	require.NoError(t, db.Exec(`
		INSERT INTO users (name, email, password_hash, role)
		VALUES ('Ana', 'Ana@Example.COM', 'hash-irrelevante', 'admin')
	`).Error)

	var achados int64
	require.NoError(t, db.Raw(
		`SELECT count(*) FROM users WHERE email = ?`, "ana@example.com",
	).Scan(&achados).Error)
	assert.EqualValues(t, 1, achados, "o e-mail gravado com maiusculas tem que casar em minusculas")

	err := db.Exec(`
		INSERT INTO users (name, email, password_hash, role)
		VALUES ('Outra Ana', 'ANA@example.com', 'hash-irrelevante', 'viewer')
	`).Error
	require.Error(t, err, "o unique de e-mail tem que valer ignorando a caixa")
}

// O plano proibe float para dinheiro e dimensao. Este teste falha se alguem
// trocar NUMERIC por double: 0.07 e 8.20 nao tem representacao exata em binario,
// e o valor volta como 0.06999... ou 8.199...
func TestNumeric_NaoPerdeCasas(t *testing.T) {
	db := pgtest.Reset(t)
	repo := postgres.NewResourceRepository[entity.Product](db, entity.ProductSpec)
	ator := adminAtor(t, db)

	// Valores escolhidos por nao serem representaveis em binario.
	criado, err := repo.Create(t.Context(), ator, entity.Changes{
		"description":   "Produto de centavos",
		"price":         decimal.RequireFromString("0.07"),
		"cost":          decimal.RequireFromString("8.20"),
		"monthly_sales": decimal.RequireFromString("9999999999.99"),
	})
	require.NoError(t, err)

	lido, err := repo.Get(t.Context(), ator, idDe(t, criado))
	require.NoError(t, err)

	valores := precosDe(t, db, idDe(t, criado))
	assert.Equal(t, "0.07", valores["price"], "centavos nao podem virar 0.069999")
	assert.Equal(t, "8.20", valores["cost"])
	assert.Equal(t, "9999999999.99", valores["monthly_sales"], "o limite de NUMERIC(12,2) tem que caber")
	assert.NotNil(t, lido)
}

// Round-trip de NUMERIC(8,2)[]. Este e o bug da F4: o GORM via []decimal.Decimal
// e tratava como relacao has-many, e o POST devolvia 500. Nenhum teste de shape
// pegou — so o primeiro curl.
func TestDecimalArray_RoundTrip(t *testing.T) {
	db := pgtest.Reset(t)
	repo := postgres.NewResourceRepository[entity.Equipment](db, entity.EquipmentSpec)
	ator := adminAtor(t, db)

	alturas := entity.DecimalArray{
		decimal.RequireFromString("30.50"),
		decimal.RequireFromString("42.00"),
		decimal.RequireFromString("18.25"),
	}

	criado, err := repo.Create(t.Context(), ator, entity.Changes{
		"name":           "Gondola de teste",
		"equipment_type": "Gondola",
		"height":         decimal.RequireFromString("200.00"),
		"width":          decimal.RequireFromString("120.00"),
		"num_shelves":    3,
		"shelf_heights":  alturas,
	})
	require.NoError(t, err, "criar equipamento com numeric[] nao pode dar erro")

	lido, err := repo.Get(t.Context(), ator, idDe(t, criado))
	require.NoError(t, err)

	var voltou entity.DecimalArray
	require.NoError(t, db.Raw(
		`SELECT shelf_heights FROM equipment WHERE id = ?`, idDe(t, lido),
	).Row().Scan(&voltou))

	require.Len(t, voltou, len(alturas))
	for i := range alturas {
		assert.True(t, alturas[i].Equal(voltou[i]),
			"posicao %d: gravou %s e voltou %s", i, alturas[i], voltou[i])
	}
}

// layout_data e JSONB e a API devolve objeto. O teste grava um layout aninhado e
// confere que a estrutura volta inteira — nao um texto escapado.
func TestJSONB_LayoutDataRoundTrip(t *testing.T) {
	db := pgtest.Reset(t)
	loja := criaLoja(t, db, "Loja do layout")
	equipamento := criaEquipamento(t, db, "Gondola do layout")
	repo := postgres.NewResourceRepository[entity.Planogram](db, entity.PlanogramSpec)
	ator := adminAtor(t, db)

	layout := entity.JSONObject{
		"shelves": []any{
			map[string]any{"index": float64(0), "items": []any{
				map[string]any{"product_id": "p-1", "facings": float64(3)},
			}},
		},
		"meta": map[string]any{"origem": "teste de integracao"},
	}

	criado, err := repo.Create(t.Context(), ator, entity.Changes{
		"name":         "Planograma de teste",
		"store_id":     loja,
		"equipment_id": equipamento,
		"layout_data":  layout,
	})
	require.NoError(t, err)

	var voltou entity.JSONObject
	require.NoError(t, db.Raw(
		`SELECT layout_data FROM planograms WHERE id = ?`, idDe(t, criado),
	).Row().Scan(&voltou))

	assert.Equal(t, layout, voltou, "o JSONB tem que voltar como estrutura, nao como string")

	// Prova que o Postgres esta guardando JSONB de verdade, e nao texto: so em
	// jsonb o operador -> funciona.
	var origem string
	require.NoError(t, db.Raw(
		`SELECT layout_data -> 'meta' ->> 'origem' FROM planograms WHERE id = ?`, idDe(t, criado),
	).Row().Scan(&origem))
	assert.Equal(t, "teste de integracao", origem)
}

// version e updated_by tem que mudar na mesma UPDATE. Um teste de shape ve a
// clausula; so o banco prova que o valor final incrementou.
func TestVersion_IncrementaACadaEscrita(t *testing.T) {
	db := pgtest.Reset(t)
	autor := criaUsuario(t, db, "editor@example.com", "editor")
	repo := postgres.NewResourceRepository[entity.Store](db, entity.StoreSpec)
	ator := authz.Actor{UserID: autor, Role: authz.RoleAdmin, ScopeAllStores: true}

	criado, err := repo.Create(t.Context(), ator, entity.Changes{"name": "Loja versionada"})
	require.NoError(t, err)
	id := idDe(t, criado)

	assert.EqualValues(t, 1, versaoDe(t, db, "stores", id), "a criacao nasce na versao 1")

	for esperada := 2; esperada <= 4; esperada++ {
		_, err := repo.Update(t.Context(), ator, id, entity.Changes{
			"city": "Cidade " + string(rune('A'+esperada)),
		})
		require.NoError(t, err)
		assert.EqualValues(t, esperada, versaoDe(t, db, "stores", id))
	}

	var updatedBy uuid.UUID
	require.NoError(t, db.Raw(`SELECT updated_by FROM stores WHERE id = ?`, id).Row().Scan(&updatedBy))
	assert.Equal(t, autor, updatedBy, "updated_by tem que gravar quem escreveu")
}

// Soft delete: a linha continua no banco e desaparece das leituras. Sem isto o
// DELETE pareceria funcionar e o registro voltaria na listagem.
func TestSoftDelete_SaiDasLeiturasEFicaNoBanco(t *testing.T) {
	db := pgtest.Reset(t)
	repo := postgres.NewResourceRepository[entity.Store](db, entity.StoreSpec)
	ator := adminAtor(t, db)

	criado, err := repo.Create(t.Context(), ator, entity.Changes{"name": "Loja que sai"})
	require.NoError(t, err)
	id := idDe(t, criado)

	require.NoError(t, repo.Delete(t.Context(), ator, id))

	_, err = repo.Get(t.Context(), ator, id)
	require.ErrorIs(t, err, derr.ErrNotFound, "apagada nao pode ser lida")

	lista, err := repo.List(t.Context(), ator, entity.ListQuery{Limit: 50})
	require.NoError(t, err)
	assert.Empty(t, lista, "apagada nao pode aparecer na listagem")

	var comDeletedAt int64
	require.NoError(t, db.Raw(
		`SELECT count(*) FROM stores WHERE id = ? AND deleted_at IS NOT NULL`, id,
	).Scan(&comDeletedAt).Error)
	assert.EqualValues(t, 1, comDeletedAt, "soft delete mantem a linha com deleted_at preenchido")
}

// Escopo por loja: fora do escopo o recurso **nao existe** para o ator. O filtro
// acontece no SQL, entao e aqui que se prova.
func TestEscopoPorLoja_ForaDoEscopoNaoExiste(t *testing.T) {
	db := pgtest.Reset(t)
	repo := postgres.NewResourceRepository[entity.Store](db, entity.StoreSpec)
	admin := adminAtor(t, db)

	minha, err := repo.Create(t.Context(), admin, entity.Changes{"name": "Loja permitida"})
	require.NoError(t, err)
	outra, err := repo.Create(t.Context(), admin, entity.Changes{"name": "Loja de fora"})
	require.NoError(t, err)

	restrito := authz.Actor{
		UserID:         uuid.New(),
		Role:           authz.RoleEditor,
		ScopeAllStores: false,
		StoreIDs:       []uuid.UUID{idDe(t, minha)},
	}

	lida, err := repo.Get(t.Context(), restrito, idDe(t, minha))
	require.NoError(t, err, "a loja do escopo tem que ser legivel")
	assert.NotNil(t, lida)

	_, err = repo.Get(t.Context(), restrito, idDe(t, outra))
	require.ErrorIs(t, err, derr.ErrNotFound,
		"fora do escopo responde 404, nao 403: 403 confirmaria que o recurso existe")

	lista, err := repo.List(t.Context(), restrito, entity.ListQuery{Limit: 50})
	require.NoError(t, err)
	assert.Len(t, lista, 1, "a listagem so pode trazer o que esta no escopo")
}

// Ator sem nenhuma loja nao ve nada — e nao vaza a base inteira, que seria o
// resultado de um `IN ()` mal montado.
func TestEscopoPorLoja_SemLojaNaoVeNada(t *testing.T) {
	db := pgtest.Reset(t)
	repo := postgres.NewResourceRepository[entity.Store](db, entity.StoreSpec)

	_, err := repo.Create(t.Context(), adminAtor(t, db), entity.Changes{"name": "Loja qualquer"})
	require.NoError(t, err)

	semLoja := authz.Actor{UserID: uuid.New(), Role: authz.RoleViewer, ScopeAllStores: false}

	lista, err := repo.List(t.Context(), semLoja, entity.ListQuery{Limit: 50})
	require.NoError(t, err)
	assert.Empty(t, lista)
}
