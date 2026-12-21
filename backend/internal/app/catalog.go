package app

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// catalog: categorias, biblioteca de imagens e imagens do produto. Referência:
// src/mocks/catalog-library-handlers.ts e catalog-library-data.ts. As imagens e
// os vínculos com produtos ficam em catalog_images.go.

func (a *API) catalogRoutes() []Route {
	upload := post("/images", perms(PermImageView, PermImageManage), a.uploadImage)
	// O multipart leva, além do arquivo, as fronteiras, os cabeçalhos das partes,
	// o nome e o texto alternativo. O limite da rota fica um pouco acima do limite
	// do arquivo, que o handler confere à parte.
	upload.MaxBody = a.imageFileLimit() + imageUploadOverhead
	return []Route{
		get("/categories", perms(PermCategoryView), a.listCategories),
		get("/categories/{id}", perms(PermCategoryView), a.getCategory),
		post("/categories", perms(PermCategoryView, PermCategoryManage), a.createCategory),
		patch("/categories/{id}", perms(PermCategoryView, PermCategoryManage), a.updateCategory),
		get("/images", perms(PermImageView), a.listImages),
		upload,
		get("/images/{id}", perms(PermImageView), a.getImage),
		patch("/images/{id}", perms(PermImageView, PermImageManage), a.updateImage),
		get("/images/{id}/content", perms(PermImageView), a.getImageContent),
		get("/images/{id}/products", perms(PermImageView, PermProductView), a.listImageUsages),
		get("/products/{id}/images", perms(PermProductView, PermImageView), a.listProductImages),
		patch("/products/{id}/images/{position}", perms(PermProductView, PermProductEdit, PermImageView), a.linkProductImage),
	}
}

// ---------------------------------------------------------------- categorias

// Category é o tipo Category do contrato. productCount conta os produtos que
// gravam o nome da categoria.
type Category struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Active       bool      `json:"active"`
	UpdatedAt    time.Time `json:"updatedAt"`
	ProductCount int64     `json:"productCount"`
}

const invalidCategoryMessage = "Revise o nome, a descrição e a situação da categoria."

func errCategoryNotFound() *Error {
	return errNotFound("CATEGORY_NOT_FOUND", "Categoria não encontrada na empresa ativa.")
}

func errDuplicateCategory() *Error {
	return errConflict("DUPLICATE_CATEGORY_NAME", "Já existe uma categoria com esse nome na empresa.")
}

// catalogCategories projeta as linhas com productCount.
func catalogCategories(db *gorm.DB, companyID string, rows []categoryRow) ([]Category, error) {
	out := make([]Category, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.Name
	}
	var counts []struct {
		Category string
		Total    int64
	}
	if err := db.Raw(
		"SELECT category, count(*) AS total FROM products WHERE company_id = ? AND category IN ? GROUP BY category",
		companyID, names,
	).Scan(&counts).Error; err != nil {
		return nil, internal("contar produtos das categorias", err)
	}
	byName := make(map[string]int64, len(counts))
	for _, c := range counts {
		byName[c.Category] = c.Total
	}
	for i, row := range rows {
		out[i] = Category{
			ID: row.ID, Name: row.Name, Description: row.Description, Active: row.Active,
			UpdatedAt: row.UpdatedAt.UTC(), ProductCount: byName[row.Name],
		}
	}
	return out, nil
}

// findCatalogCategory busca a categoria da empresa. lock trava a linha até o fim
// da transação (edição).
func findCatalogCategory(db *gorm.DB, companyID, id string, lock bool) (*categoryRow, error) {
	q := db.Where("company_id = ? AND id = ?", companyID, id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var rows []categoryRow
	if err := q.Limit(1).Find(&rows).Error; err != nil {
		return nil, internal("buscar categoria", err)
	}
	if len(rows) == 0 {
		return nil, errCategoryNotFound()
	}
	return &rows[0], nil
}

// listCategories filtra por nome e descrição e por situação, e ordena pelo nome
// como localeCompare(…, 'pt-BR') no mock. As categorias de uma empresa são
// poucas: a lista é montada em memória.
func (a *API) listCategories(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	db := a.db.WithContext(ctx)
	var rows []categoryRow
	if err := db.Where("company_id = ?", scope.CompanyID).Order("seq DESC").Find(&rows).Error; err != nil {
		return internal("listar categorias", err)
	}
	search := query(r, "search")
	matched := make([]categoryRow, 0, len(rows))
	for _, row := range rows {
		if matchesSearch(search, row.Name, row.Description) && catalogParam(r, "status", catalogStatus(row.Active)) {
			matched = append(matched, row)
		}
	}
	catalogSort(matched, func(row categoryRow) string { return row.Name })
	page := paginate(matched, pageParams(r))
	items, err := catalogCategories(db, scope.CompanyID, page.Items)
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, Page[Category]{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

func (a *API) getCategory(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	db := a.db.WithContext(ctx)
	row, err := findCatalogCategory(db, scope.CompanyID, chi.URLParam(r, "id"), false)
	if err != nil {
		return err
	}
	items, err := catalogCategories(db, scope.CompanyID, []categoryRow{*row})
	if err != nil {
		return err
	}
	return writeJSON(w, r, http.StatusOK, items[0])
}

type categoryInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Active      *bool   `json:"active"`
}

// valid reproduz o schema do mock: textos aparados, nome com 1 a 120
// caracteres, descrição com até 500 e situação obrigatória.
func (f *categoryInput) valid() bool {
	if f.Name == nil || f.Description == nil || f.Active == nil {
		return false
	}
	*f.Name = strings.TrimSpace(*f.Name)
	*f.Description = strings.TrimSpace(*f.Description)
	return catalogText(*f.Name, 1, 120) && catalogText(*f.Description, 0, 500)
}

func (a *API) createCategory(w http.ResponseWriter, r *http.Request) error {
	return a.saveCategory(w, r, "")
}

func (a *API) updateCategory(w http.ResponseWriter, r *http.Request) error {
	return a.saveCategory(w, r, chi.URLParam(r, "id"))
}

// saveCategory cria (id vazio) ou edita a categoria. O nome é único na empresa
// sem distinção de caixa e acentos (name_key). Renomear mantém o ID e leva o
// novo nome a todos os registros que gravam o nome, na mesma transação.
func (a *API) saveCategory(w http.ResponseWriter, r *http.Request, id string) error {
	ctx := r.Context()
	scope := scopeFrom(ctx)
	var body categoryInput
	if err := decode(r, &body); err != nil {
		return invalidBody(err, "INVALID_CATEGORY", invalidCategoryMessage)
	}
	if !body.valid() {
		return errInvalid("INVALID_CATEGORY", invalidCategoryMessage)
	}

	var saved Category
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var previous *categoryRow
		if id != "" {
			row, err := findCatalogCategory(tx, scope.CompanyID, id, true)
			if err != nil {
				return err
			}
			previous = row
		}
		nameKey := normalize(*body.Name)
		var duplicate int64
		if err := tx.Model(&categoryRow{}).Where("company_id = ? AND name_key = ? AND id <> ?", scope.CompanyID, nameKey, id).
			Count(&duplicate).Error; err != nil {
			return internal("conferir nome da categoria", err)
		}
		if duplicate > 0 {
			return errDuplicateCategory()
		}

		now := a.now().UTC().Truncate(time.Microsecond)
		row := categoryRow{
			ID: id, CompanyID: scope.CompanyID, Name: *body.Name, NameKey: nameKey,
			Description: *body.Description, Active: *body.Active, UpdatedAt: now,
		}
		if previous == nil {
			row.ID = newID()
			if err := tx.Create(&row).Error; err != nil {
				return internal("criar categoria", err)
			}
		} else {
			if err := tx.Exec(
				"UPDATE categories SET name = ?, name_key = ?, description = ?, active = ?, updated_at = ? WHERE id = ?",
				row.Name, row.NameKey, row.Description, row.Active, row.UpdatedAt, row.ID,
			).Error; err != nil {
				return internal("atualizar categoria", err)
			}
			if previous.Name != row.Name {
				if err := renameCategoryReferences(tx, scope.CompanyID, previous.Name, row.Name, now); err != nil {
					return err
				}
			}
		}
		items, err := catalogCategories(tx, scope.CompanyID, []categoryRow{row})
		if err != nil {
			return err
		}
		saved = items[0]
		return nil
	})
	if catalogUniqueViolation(err) {
		// Duas gravações simultâneas com o mesmo nome: a segunda esbarra no
		// índice único de name_key.
		return errDuplicateCategory().WithCause(err)
	}
	if err != nil {
		return err
	}
	status := http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	return writeJSON(w, r, status, saved)
}

// renameCategoryReferences leva o novo nome a todo registro que grava o nome da
// categoria, como o mock: produtos (com nova data de atualização), planogramas,
// projetos e alocações de equipamentos nas lojas (as duas últimas com nova
// revisão).
func renameCategoryReferences(tx *gorm.DB, companyID, from, to string, now time.Time) error {
	steps := []struct {
		op   string
		sql  string
		args []any
	}{
		{"renomear categoria nos produtos",
			"UPDATE products SET category = ?, updated_at = ? WHERE company_id = ? AND category = ?",
			[]any{to, now, companyID, from}},
		{"renomear categoria nos planogramas",
			"UPDATE planograms SET category = ? WHERE company_id = ? AND category = ?",
			[]any{to, companyID, from}},
		{"renomear categoria nos projetos",
			"UPDATE projects SET category = ?, updated_at = ?, revision = revision + 1 WHERE company_id = ? AND category = ?",
			[]any{to, now, companyID, from}},
		{"renomear categoria nos equipamentos das lojas",
			"UPDATE store_fixtures SET category = ?, revision = revision + 1 WHERE company_id = ? AND category = ?",
			[]any{to, companyID, from}},
	}
	for _, step := range steps {
		if err := tx.Exec(step.sql, step.args...).Error; err != nil {
			return internal(step.op, err)
		}
	}
	return nil
}

// ---------------------------------------------------------------- utilitários do módulo

// catalogStatus é o status() do mock: a situação usada no filtro `status`.
func catalogStatus(active bool) string {
	if active {
		return "active"
	}
	return "inactive"
}

// catalogParam reproduz matchesParam do mock: sem o parâmetro tudo passa; com
// ele, só o valor idêntico (um valor desconhecido não encontra nada).
func catalogParam(r *http.Request, key, value string) bool {
	param := r.URL.Query().Get(key)
	return param == "" || param == value
}

// catalogSort ordena como localeCompare(…, 'pt-BR') nos mocks, de forma
// estável. A ordenação de x/text/collate é a mesma do ICU usado pelo navegador.
func catalogSort[T any](items []T, key func(T) string) {
	collator := collate.New(language.BrazilianPortuguese)
	sort.SliceStable(items, func(i, j int) bool {
		return collator.CompareString(key(items[i]), key(items[j])) < 0
	})
}

// catalogText confere o tamanho de um texto como o zod do mock, que conta
// unidades UTF-16 (String.length), e recusa o caractere nulo, que o Postgres não
// grava em colunas de texto.
func catalogText(value string, minLen, maxLen int) bool {
	if strings.ContainsRune(value, 0) {
		return false
	}
	units := 0
	for _, r := range value {
		if r > 0xFFFF {
			units += 2
		} else {
			units++
		}
	}
	return units >= minLen && units <= maxLen
}

// catalogUniqueViolation diz se o erro veio de um índice único do Postgres
// (SQLSTATE 23505). Usa a interface do erro do driver para não depender dele.
func catalogUniqueViolation(err error) bool {
	var state interface{ SQLState() string }
	return err != nil && errors.As(err, &state) && state.SQLState() == "23505"
}
