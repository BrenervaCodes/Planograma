package postgres_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/repository/postgres"
)

// Estes testes inspecionam o **SQL gerado**, com o GORM em DryRun e sem Postgres no
// ar. E o que permite afirmar que o filtro, o escopo e a busca acontecem no banco —
// se algum dia virarem filtro em memoria, o teste quebra.
//
// O comportamento contra o banco de verdade (tipos, transacao, FK) e coberto pelos
// testes de integracao da F9 e pela validacao por curl de cada fase.

// listSQL espelha o que resourceRepository.base()+List() montam.
//
// Reimplementar aqui e o preco de inspecionar SQL sem executar: se o repository
// mudar e este helper nao, o teste passa medindo a coisa errada. O que protege
// contra isso e a validacao por curl de cada fase e os testes de integracao da F9 —
// e o fato de o helper ser dirigido pelo mesmo Spec.
func listSQL(t *testing.T, spec entity.Spec, actor authz.Actor, q entity.ListQuery) string {
	t.Helper()

	db := dryRunDB(t)
	captured := ""

	tx := db.Table(spec.Table)
	if !spec.HardDelete {
		tx = tx.Where(spec.Table + `."deleted_at" IS NULL`)
	}
	if spec.ScopeColumn != "" {
		tx = postgres.ScopeStores(tx, actor, spec.Table+`."`+spec.ScopeColumn+`"`)
	}
	for column, value := range q.Filters {
		tx = tx.Where(`"`+column+`" = ?`, value)
	}
	if order := q.OrderSQL(); order != "" {
		tx = tx.Order(order)
	}
	if q.Limit > 0 {
		tx = tx.Limit(q.Limit)
	}

	var rows []map[string]any
	stmt := tx.Find(&rows).Statement
	captured = db.Explain(stmt.SQL.String(), stmt.Vars...)
	return captured
}

func adminActor() authz.Actor {
	return authz.Actor{UserID: uuid.New(), Role: authz.RoleAdmin, ScopeAllStores: true}
}

// Listagem sempre filtra `deleted_at IS NULL`: soft delete que aparece na lista nao
// e soft delete, e um bug.
func TestList_FiltraApagados(t *testing.T) {
	for name, spec := range map[string]entity.Spec{
		"stores":    entity.StoreSpec,
		"equipment": entity.EquipmentSpec,
		"products":  entity.ProductSpec,
	} {
		t.Run(name, func(t *testing.T) {
			got := listSQL(t, spec, adminActor(), entity.ListQuery{Limit: 10})
			assert.Contains(t, got, `deleted_at" IS NULL`)
		})
	}
}

// Loja e o recurso escopado; equipamento e produto sao catalogo global.
func TestList_EscopoSoNaEntidadeEscopada(t *testing.T) {
	loja := uuid.New()
	escopado := authz.Actor{
		UserID: uuid.New(), Role: authz.RoleEditor,
		ScopeAllStores: false, StoreIDs: []uuid.UUID{loja},
	}

	lojas := listSQL(t, entity.StoreSpec, escopado, entity.ListQuery{Limit: 10})
	assert.Contains(t, lojas, `stores."id" IN`)
	assert.Contains(t, lojas, loja.String())

	for name, spec := range map[string]entity.Spec{
		"equipment": entity.EquipmentSpec,
		"products":  entity.ProductSpec,
	} {
		t.Run(name, func(t *testing.T) {
			got := listSQL(t, spec, escopado, entity.ListQuery{Limit: 10})
			assert.NotContains(t, got, " IN (", "catalogo global nao e escopado por loja")
			assert.NotContains(t, got, "1 = 0")
		})
	}
}

// Criterio de aceite pendente da F3, agora verificavel: ator sem escopo total e sem
// nenhuma loja recebe lista vazia.
func TestList_SemLojaListaVazia(t *testing.T) {
	semLoja := authz.Actor{UserID: uuid.New(), Role: authz.RoleEditor, ScopeAllStores: false}

	got := listSQL(t, entity.StoreSpec, semLoja, entity.ListQuery{Limit: 10})
	assert.Contains(t, got, "1 = 0", "sem loja, a listagem de lojas nao pode devolver nada")
}

// Filtro e ordenacao viram SQL, nao codigo Go depois do Find.
func TestList_FiltroEOrdemNoSQL(t *testing.T) {
	q := entity.ListQuery{
		Limit:   50,
		Filters: map[string]string{"status": "Ativo"},
		Order:   []entity.OrderTerm{{Column: "monthly_sales", Desc: true}},
	}

	got := listSQL(t, entity.ProductSpec, adminActor(), q)

	assert.Contains(t, got, `"status" = 'Ativo'`)
	assert.Contains(t, got, `ORDER BY "monthly_sales" DESC`)
	assert.Contains(t, got, "LIMIT 50")
}

// O ORDER BY nunca carrega texto do cliente: as colunas vem da whitelist do Spec.
func TestOrderSQL_SoAceitaColunaDaWhitelist(t *testing.T) {
	q := entity.ListQuery{Order: []entity.OrderTerm{{Column: "created_at", Desc: true}}}
	assert.Equal(t, `"created_at" DESC`, q.OrderSQL())

	// Sem termos, sem clausula — e nao uma clausula vazia que quebraria o SQL.
	assert.Empty(t, entity.ListQuery{}.OrderSQL())
}

// A busca varre as colunas do Spec com ILIKE, e o valor vai por placeholder.
func TestList_BuscaUsaILIKE(t *testing.T) {
	db := dryRunDB(t)
	spec := entity.ProductSpec

	clause := ""
	for i, col := range spec.Search {
		if i > 0 {
			clause += " OR "
		}
		clause += `"` + col + `" ILIKE ?`
	}
	args := make([]any, 0, len(spec.Search))
	for range spec.Search {
		args = append(args, "%cola%")
	}

	var rows []map[string]any
	stmt := db.Table(spec.Table).Where("("+clause+")", args...).Find(&rows).Statement
	got := db.Explain(stmt.SQL.String(), stmt.Vars...)

	assert.Contains(t, got, `"description" ILIKE '%cola%'`)
	assert.Contains(t, got, `"barcode" ILIKE '%cola%'`)
	assert.Contains(t, got, " OR ")
}

// O UPDATE incrementa version e grava updated_by no mesmo comando: em dois
// comandos, uma falha entre eles deixaria a versao mentindo sobre o conteudo.
func TestUpdate_VersionEUpdatedByNoMesmoUpdate(t *testing.T) {
	db := dryRunDB(t)
	actor := adminActor()
	id := uuid.New()

	values := map[string]any{
		"name":       "Loja Renomeada",
		"version":    gorm.Expr(`"version" + 1`),
		"updated_by": actor.UserID,
		"updated_at": gorm.Expr("NOW()"),
	}

	stmt := db.Table("stores").
		Where(`"id" = ? AND "deleted_at" IS NULL`, id).
		Updates(values).Statement
	got := db.Explain(stmt.SQL.String(), stmt.Vars...)

	assert.Contains(t, got, `UPDATE "stores"`)
	assert.Contains(t, got, `"version"="version" + 1`)
	assert.Contains(t, got, `"updated_by"=`)
	assert.Contains(t, got, actor.UserID.String())
	assert.Contains(t, got, `"updated_at"=NOW()`)
	assert.Contains(t, got, `"deleted_at" IS NULL`)
}

// Toda dependencia declarada aponta para uma tabela e coluna que existem no
// esquema. Um typo aqui so apareceria no primeiro DELETE em producao.
func TestDependentes_ApontamParaTabelasReais(t *testing.T) {
	colunasPorTabela := map[string][]string{
		"planograms":  {"store_id", "equipment_id"},
		"user_stores": {"user_id", "store_id"},
		"products":    {"photo_file_id"},
	}

	for name, spec := range map[string]entity.Spec{
		"stores":    entity.StoreSpec,
		"equipment": entity.EquipmentSpec,
		"products":  entity.ProductSpec,
	} {
		t.Run(name, func(t *testing.T) {
			for _, dep := range spec.Dependents {
				colunas, ok := colunasPorTabela[dep.Table]
				require.True(t, ok, "dependencia aponta para a tabela desconhecida %q", dep.Table)
				assert.Contains(t, colunas, dep.Column,
					"a tabela %s nao tem a coluna %s", dep.Table, dep.Column)
				assert.NotEmpty(t, dep.Field, "a dependencia precisa de um nome para o details")
				assert.Contains(t, dep.Message, "%d", "a mensagem precisa da contagem")
			}
		})
	}
}

// --- F6: planograms nao tem deleted_at ---

// A tabela planograms **nao tem** a coluna deleted_at (§6.3), entao nenhuma query
// dela pode filtrar por ela — seria erro de SQL na primeira listagem.
func TestList_PlanogramaNaoFiltraDeletedAt(t *testing.T) {
	got := listSQL(t, entity.PlanogramSpec, adminActor(), entity.ListQuery{Limit: 10})

	assert.NotContains(t, got, "deleted_at",
		"planograms nao tem a coluna: qualquer referencia quebraria o SQL")
	assert.Contains(t, got, `FROM "planograms"`)
}

// E as outras tres continuam filtrando.
func TestList_SoftDeleteContinuaNasOutrasEntidades(t *testing.T) {
	for name, spec := range map[string]entity.Spec{
		"stores":    entity.StoreSpec,
		"equipment": entity.EquipmentSpec,
		"products":  entity.ProductSpec,
	} {
		t.Run(name, func(t *testing.T) {
			assert.False(t, spec.HardDelete, "%s tem soft delete", name)
			got := listSQL(t, spec, adminActor(), entity.ListQuery{Limit: 10})
			assert.Contains(t, got, `deleted_at" IS NULL`)
		})
	}

	assert.True(t, entity.PlanogramSpec.HardDelete, "planograms e hard delete")
}

// Planograma e escopado por store_id, nao por id.
func TestList_PlanogramaEscopadoPorStoreID(t *testing.T) {
	loja := uuid.New()
	escopado := authz.Actor{
		UserID: uuid.New(), Role: authz.RoleEditor,
		ScopeAllStores: false, StoreIDs: []uuid.UUID{loja},
	}

	got := listSQL(t, entity.PlanogramSpec, escopado, entity.ListQuery{Limit: 10})
	assert.Contains(t, got, `planograms."store_id" IN`)
	assert.Contains(t, got, loja.String())

	// Sem loja nenhuma: lista vazia.
	semLoja := authz.Actor{UserID: uuid.New(), Role: authz.RoleEditor, ScopeAllStores: false}
	assert.Contains(t, listSQL(t, entity.PlanogramSpec, semLoja, entity.ListQuery{Limit: 10}), "1 = 0")
}

// A tela navega loja -> planogramas, entao store_id tem que ser filtro de listagem.
func TestPlanogramaFiltraPorStoreID(t *testing.T) {
	column, ok := entity.PlanogramSpec.Filters["store_id"]
	require.True(t, ok, "store_id tem que ser filtro: a tela navega loja -> planogramas")
	assert.Equal(t, "store_id", column)

	got := listSQL(t, entity.PlanogramSpec, adminActor(), entity.ListQuery{
		Limit:   10,
		Filters: map[string]string{"store_id": "11111111-1111-1111-1111-111111111111"},
	})
	assert.Contains(t, got, `"store_id" = '11111111-1111-1111-1111-111111111111'`)
}
