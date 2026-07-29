//go:build integration

package integration_test

import (
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"planograma/backend/internal/domain/authz"
)

// adminAtor cria um usuario admin de verdade e devolve o ator correspondente.
//
// O usuario precisa **existir**: `created_by`/`updated_by` sao FK para users, e um
// UUID inventado faz toda escrita falhar com violacao de chave estrangeira.
func adminAtor(t *testing.T, db *gorm.DB) authz.Actor {
	t.Helper()
	id := criaUsuario(t, db, "ator.admin@example.com", "admin")
	return authz.Actor{UserID: id, Role: authz.RoleAdmin, ScopeAllStores: true}
}

// idDe le o campo ID de qualquer entidade por reflexao.
//
// Generico com restricao de campo nao existe em Go, e escrever um helper por
// entidade multiplicaria o mesmo codigo cinco vezes.
func idDe(t *testing.T, entidade any) uuid.UUID {
	t.Helper()
	require.NotNil(t, entidade)

	v := reflect.ValueOf(entidade)
	for v.Kind() == reflect.Pointer {
		require.False(t, v.IsNil(), "entidade nula")
		v = v.Elem()
	}
	campo := v.FieldByName("ID")
	require.True(t, campo.IsValid(), "a entidade %T nao tem campo ID", entidade)

	id, ok := campo.Interface().(uuid.UUID)
	require.True(t, ok, "o ID de %T nao e uuid.UUID", entidade)
	return id
}

// precosDe le as colunas NUMERIC do produto **como texto**.
//
// O cast para text e o ponto: pedir ao driver que devolva float perderia
// exatamente a precisao que o teste quer medir.
func precosDe(t *testing.T, db *gorm.DB, id uuid.UUID) map[string]string {
	t.Helper()

	var linha struct {
		Price        *string
		Cost         *string
		MonthlySales *string
	}
	err := db.Raw(`
		SELECT price::text AS price, cost::text AS cost, monthly_sales::text AS monthly_sales
		FROM products WHERE id = ?
	`, id).Scan(&linha).Error
	require.NoError(t, err)

	out := map[string]string{}
	if linha.Price != nil {
		out["price"] = *linha.Price
	}
	if linha.Cost != nil {
		out["cost"] = *linha.Cost
	}
	if linha.MonthlySales != nil {
		out["monthly_sales"] = *linha.MonthlySales
	}
	return out
}

// versaoDe le a coluna version de qualquer tabela versionada.
func versaoDe(t *testing.T, db *gorm.DB, tabela string, id uuid.UUID) int {
	t.Helper()
	var versao int
	// A tabela vem de literal no teste, nunca de entrada externa.
	err := db.Raw(`SELECT version FROM `+tabela+` WHERE id = ?`, id).Row().Scan(&versao)
	require.NoError(t, err)
	return versao
}

// criaLoja insere uma loja direto no banco e devolve o id.
func criaLoja(t *testing.T, db *gorm.DB, nome string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := db.Raw(
		`INSERT INTO stores (name) VALUES (?) RETURNING id`, nome,
	).Row().Scan(&id)
	require.NoError(t, err)
	return id
}

// criaEquipamento insere um equipamento minimo e devolve o id.
func criaEquipamento(t *testing.T, db *gorm.DB, nome string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := db.Raw(`
		INSERT INTO equipment (name, equipment_type, height, width, num_shelves)
		VALUES (?, 'Gondola', 200.00, 120.00, 4) RETURNING id
	`, nome).Row().Scan(&id)
	require.NoError(t, err)
	return id
}

// criaUsuario insere um usuario com hash irrelevante — os testes que precisam de
// senha de verdade passam pelo AuthService.
func criaUsuario(t *testing.T, db *gorm.DB, email, role string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := db.Raw(`
		INSERT INTO users (name, email, password_hash, role)
		VALUES (?, ?, 'hash-irrelevante', ?) RETURNING id
	`, email, email, role).Row().Scan(&id)
	require.NoError(t, err)
	return id
}

// criaPlanograma amarra um planograma a uma loja, para os testes de dependencia.
//
// equipment_id e NOT NULL no schema, entao o equipamento vem junto.
func criaPlanograma(t *testing.T, db *gorm.DB, nome string, storeID uuid.UUID) uuid.UUID {
	t.Helper()
	equipamento := criaEquipamento(t, db, "Equipamento de "+nome)

	var id uuid.UUID
	err := db.Raw(`
		INSERT INTO planograms (name, store_id, equipment_id, layout_data)
		VALUES (?, ?, ?, '{}'::jsonb) RETURNING id
	`, nome, storeID, equipamento).Row().Scan(&id)
	require.NoError(t, err)
	return id
}
