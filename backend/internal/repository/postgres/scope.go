package postgres

import (
	"gorm.io/gorm"

	"planograma/backend/internal/domain/authz"
)

// ScopeStores restringe a query as lojas que o ator alcanca.
//
// E o **unico** helper de escopo: todo repository de recurso escopado passa por
// aqui, para a regra existir em um lugar so. Duplicar isso e como um recurso novo
// nasce sem escopo e ninguem percebe.
//
// A filtragem acontece **no banco**. Carregar tudo e filtrar em memoria depois e
// proibido: alem do desperdicio, a primeira vez que alguem esquecer o filtro do
// lado do Go os dados de outra loja vazam.
//
// Ator sem escopo total e sem nenhuma loja recebe `1 = 0` — lista vazia. Devolver
// a query sem filtro nesse caso seria dar acesso a tudo justamente a quem nao tem
// acesso a nada.
func ScopeStores(db *gorm.DB, a authz.Actor, col string) *gorm.DB {
	if a.Role == authz.RoleAdmin || a.ScopeAllStores {
		return db
	}
	if len(a.StoreIDs) == 0 {
		return db.Where("1 = 0")
	}
	return db.Where(col+" IN (?)", a.StoreIDs)
}
