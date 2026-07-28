package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

// pgForeignKeyViolation e o SQLSTATE de violacao de FK. Rede de seguranca: se uma
// dependencia escapar da contagem, o banco barra e traduzimos para 409.
const pgForeignKeyViolation = "23503"

type resourceRepository[T any] struct {
	db   *gorm.DB
	spec entity.Spec
}

// NewResourceRepository monta o CRUD de um recurso a partir do Spec.
func NewResourceRepository[T any](db *gorm.DB, spec entity.Spec) repository.ResourceRepository[T] {
	return &resourceRepository[T]{db: db, spec: spec}
}

// base aplica o que vale para toda leitura: tabela certa, nao apagado, e o escopo
// por loja do ator.
func (r *resourceRepository[T]) base(ctx context.Context, actor authz.Actor) *gorm.DB {
	q := r.db.WithContext(ctx).Table(r.spec.Table)
	if !r.spec.HardDelete {
		q = q.Where(r.spec.Table + `."deleted_at" IS NULL`)
	}
	if r.spec.ScopeColumn != "" {
		q = ScopeStores(q, actor, r.spec.Table+`."`+r.spec.ScopeColumn+`"`)
	}
	return q
}

func (r *resourceRepository[T]) List(ctx context.Context, actor authz.Actor, q entity.ListQuery) ([]T, error) {
	tx := r.base(ctx, actor)

	// Busca e filtros vao **no banco**. Carregar tudo e filtrar em memoria seria
	// desperdicio e, no caso do escopo, vazamento esperando acontecer.
	if q.Search != "" && len(r.spec.Search) > 0 {
		tx = tx.Where(r.searchClause(), r.searchArgs(q.Search)...)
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

	rows := make([]T, 0)
	if err := tx.Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("listar %s: %w", r.spec.Name, err)
	}
	return rows, nil
}

// searchClause monta `(col1 ILIKE ? OR col2 ILIKE ? ...)`. As colunas vem do Spec,
// nunca do cliente; o valor vai por placeholder.
func (r *resourceRepository[T]) searchClause() string {
	var b strings.Builder
	for i, col := range r.spec.Search {
		if i > 0 {
			b.WriteString(" OR ")
		}
		b.WriteString(`"` + col + `" ILIKE ?`)
	}
	return "(" + b.String() + ")"
}

func (r *resourceRepository[T]) searchArgs(search string) []any {
	// Escapa os curingas do LIKE para uma busca por "100%" nao virar "qualquer
	// coisa comecando com 100".
	escaped := ""
	for _, c := range search {
		if c == '%' || c == '_' || c == '\\' {
			escaped += `\`
		}
		escaped += string(c)
	}

	args := make([]any, 0, len(r.spec.Search))
	for range r.spec.Search {
		args = append(args, "%"+escaped+"%")
	}
	return args
}

func (r *resourceRepository[T]) Get(ctx context.Context, actor authz.Actor, id uuid.UUID) (*T, error) {
	var row T
	err := r.base(ctx, actor).Where(r.spec.Table+`."id" = ?`, id).Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, r.notFound()
		}
		return nil, fmt.Errorf("buscar %s: %w", r.spec.Name, err)
	}
	return &row, nil
}

func (r *resourceRepository[T]) ExistsInScope(ctx context.Context, actor authz.Actor, id uuid.UUID) (bool, error) {
	var count int64
	err := r.base(ctx, actor).Where(r.spec.Table+`."id" = ?`, id).Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("verificar %s: %w", r.spec.Name, err)
	}
	return count > 0, nil
}

func (r *resourceRepository[T]) Create(ctx context.Context, actor authz.Actor, changes entity.Changes) (*T, error) {
	values := make(map[string]any, len(changes)+4)
	for col, v := range changes {
		values[col] = v
	}

	id := uuid.New()
	values["id"] = id
	values["created_by"] = actor.UserID
	values["updated_by"] = actor.UserID

	err := r.db.WithContext(ctx).Table(r.spec.Table).Create(values).Error
	if err != nil {
		return nil, r.translateWrite(err)
	}
	return r.Get(ctx, actor, id)
}

func (r *resourceRepository[T]) Update(
	ctx context.Context, actor authz.Actor, id uuid.UUID, changes entity.Changes,
) (*T, error) {
	values := make(map[string]any, len(changes)+3)
	for col, v := range changes {
		values[col] = v
	}

	// version e updated_by no **mesmo** UPDATE: em dois comandos, uma falha entre
	// eles deixaria a versao mentindo sobre o conteudo.
	values["version"] = gorm.Expr(`"version" + 1`)
	values["updated_by"] = actor.UserID
	values["updated_at"] = gorm.Expr("NOW()")

	tx := r.db.WithContext(ctx).Table(r.spec.Table).Where(`"id" = ?`, id)
	if !r.spec.HardDelete {
		tx = tx.Where(`"deleted_at" IS NULL`)
	}
	if r.spec.ScopeColumn != "" {
		tx = ScopeStores(tx, actor, `"`+r.spec.ScopeColumn+`"`)
	}

	res := tx.Updates(values)
	if res.Error != nil {
		return nil, r.translateWrite(res.Error)
	}
	if res.RowsAffected == 0 {
		// Inexistente, apagado ou fora do escopo: 404 nos tres casos.
		return nil, r.notFound()
	}
	return r.Get(ctx, actor, id)
}

// Delete remove o recurso: soft delete (deleted_at) por default, ou remocao
// definitiva quando o Spec declara HardDelete — planograms nao tem a coluna.
func (r *resourceRepository[T]) Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// FOR UPDATE na linha: sem o lock, uma dependencia criada entre a contagem e
		// a remocao passaria pela checagem.
		locked := tx.Table(r.spec.Table).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").
			Where(`"id" = ?`, id)
		if !r.spec.HardDelete {
			locked = locked.Where(`"deleted_at" IS NULL`)
		}
		if r.spec.ScopeColumn != "" {
			locked = ScopeStores(locked, actor, `"`+r.spec.ScopeColumn+`"`)
		}

		// Destino em struct com string: `Take(&uuid.UUID)` nao funciona, porque
		// uuid.UUID e um [16]byte e o driver tenta escanear o texto do uuid dentro
		// do array.
		var found struct {
			ID string `gorm:"column:id"`
		}
		if err := locked.Take(&found).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return r.notFound()
			}
			return fmt.Errorf("travar %s: %w", r.spec.Name, err)
		}

		if err := r.checkDependents(tx, id); err != nil {
			return err
		}

		var res *gorm.DB
		if r.spec.HardDelete {
			res = tx.Table(r.spec.Table).Where(`"id" = ?`, id).Delete(nil)
		} else {
			res = tx.Table(r.spec.Table).
				Where(`"id" = ? AND "deleted_at" IS NULL`, id).
				Updates(map[string]any{
					"deleted_at": gorm.Expr("NOW()"),
					"updated_at": gorm.Expr("NOW()"),
					"updated_by": actor.UserID,
				})
		}
		if res.Error != nil {
			return r.translateWrite(res.Error)
		}
		if res.RowsAffected == 0 {
			return r.notFound()
		}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}

// checkDependents conta quem aponta para este recurso e devolve 409 com a
// contagem, que e a informacao que o usuario precisa para agir.
func (r *resourceRepository[T]) checkDependents(tx *gorm.DB, id uuid.UUID) error {
	var details []derr.Detail
	message := ""

	for _, dep := range r.spec.Dependents {
		var count int64
		q := tx.Table(dep.Table).Where(`"`+dep.Column+`" = ?`, id)

		// A tabela dependente pode ter soft delete (products) ou nao (planograms,
		// user_stores). So filtramos quando a coluna existe.
		if tableHasDeletedAt(dep.Table) {
			q = q.Where(`"deleted_at" IS NULL`)
		}
		if err := q.Count(&count).Error; err != nil {
			return fmt.Errorf("contar %s: %w", dep.Table, err)
		}
		if count == 0 {
			continue
		}

		details = append(details, derr.Detail{
			Field: dep.Field, Code: "in_use", Count: count,
		})
		if message == "" {
			message = fmt.Sprintf(dep.Message, count)
		}
	}

	if len(details) > 0 {
		return derr.Conflict(message, details...)
	}
	return nil
}

// tableHasDeletedAt e uma lista fixa em codigo, e nao uma consulta ao catalogo do
// Postgres: sao poucas tabelas, conhecidas em tempo de compilacao, e uma query a
// mais por DELETE nao se justifica.
func tableHasDeletedAt(table string) bool {
	switch table {
	case "stores", "equipment", "products", "files", "users":
		return true
	default: // planograms, user_stores, sessions
		return false
	}
}

func (r *resourceRepository[T]) notFound() error {
	return derr.NotFound(r.spec.NotFound)
}

// translateWrite converte erro do driver em erro de dominio, sempre pelo codigo do
// SQLSTATE — nunca comparando o texto da mensagem, que muda com versao e locale.
func (r *resourceRepository[T]) translateWrite(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case pgUniqueViolation:
			return derr.Conflict("ja existe um registro com este valor unico",
				derr.Detail{Field: pgErr.ConstraintName, Code: "duplicated"}).WithCause(err)
		case pgForeignKeyViolation:
			return derr.Conflict("registro em uso por outro recurso",
				derr.Detail{Field: pgErr.ConstraintName, Code: "in_use"}).WithCause(err)
		}
	}
	return fmt.Errorf("gravar %s: %w", r.spec.Name, err)
}
