package app

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
	"gorm.io/gorm"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/platform"
)

// HandlerFunc é o handler da API: devolve erro em vez de escrever a resposta de
// erro. O adaptador (Mount) traduz o erro no envelope padrão.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

func writeJSON(w http.ResponseWriter, r *http.Request, status int, payload any) error {
	platform.WriteJSON(w, r, status, payload)
	return nil
}

func noContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// decode lê o corpo JSON em dst. Campos desconhecidos são ignorados, como no
// schema zod dos mocks, que descarta chaves extras; a validação de cada campo
// fica no handler. Corpo acima do limite da rota vira 413.
func decode(r *http.Request, dst any) error {
	if r.Body == nil {
		return errors.New("corpo vazio")
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return (&derr.Error{Kind: derr.KindPayloadTooLarge, Msg: "O conteúdo enviado excede o limite permitido."}).WithCause(err)
		}
		return err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return errors.New("corpo vazio")
	}
	return json.Unmarshal(data, dst)
}

// Optional distingue campo ausente de campo presente (inclusive null) no corpo.
// Ex.: ProductWrite.imageId omitido preserva a imagem; null remove.
type Optional[T any] struct {
	Set   bool
	Value T
}

func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	return json.Unmarshal(data, &o.Value)
}

// Page é a resposta paginada do contrato.
type Page[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
}

// PageParams segue o mock: page começa em 1, pageSize padrão 10, máximo 100.
// Valores inválidos caem no padrão em vez de responder 400.
type PageParams struct {
	Page     int
	PageSize int
}

func (p PageParams) Offset() int { return (p.Page - 1) * p.PageSize }

func pageParams(r *http.Request) PageParams {
	read := func(key string, fallback int) int {
		value, err := strconv.Atoi(r.URL.Query().Get(key))
		if err != nil || value <= 0 {
			return fallback
		}
		return value
	}
	size := read("pageSize", 10)
	if size > 100 {
		size = 100
	}
	return PageParams{Page: read("page", 1), PageSize: size}
}

// listPage conta e busca uma página. base já deve ter os filtros (sem ORDER);
// order é aplicado só na busca, para o COUNT não carregar ordenação.
func listPage[T any](base *gorm.DB, order string, p PageParams) (Page[T], error) {
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return Page[T]{}, internal("contar registros", err)
	}
	items := make([]T, 0, p.PageSize)
	if err := base.Session(&gorm.Session{}).Order(order).Offset(p.Offset()).Limit(p.PageSize).Find(&items).Error; err != nil {
		return Page[T]{}, internal("listar registros", err)
	}
	return Page[T]{Items: items, Total: total, Page: p.Page, PageSize: p.PageSize}, nil
}

// paginate fatia uma lista já filtrada em memória (projeções calculadas).
func paginate[T any](rows []T, p PageParams) Page[T] {
	start := p.Offset()
	if start > len(rows) {
		start = len(rows)
	}
	end := start + p.PageSize
	if end > len(rows) {
		end = len(rows)
	}
	items := rows[start:end]
	if items == nil {
		items = []T{}
	}
	return Page[T]{Items: items, Total: int64(len(rows)), Page: p.Page, PageSize: p.PageSize}
}

// normalize reproduz o normalize() dos mocks: sem acentos e em minúsculas. É a
// forma usada nas colunas *_key de unicidade e nas comparações em Go.
func normalize(value string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	folded, _, err := transform.String(t, value)
	if err != nil {
		folded = value
	}
	return strings.ToLower(folded)
}

// whereSearch aplica a busca textual do mock (`search`): o texto normalizado das
// colunas precisa conter o termo normalizado. Feita no banco, com unaccent.
func whereSearch(q *gorm.DB, search string, columns ...string) *gorm.DB {
	search = strings.TrimSpace(search)
	if search == "" || len(columns) == 0 {
		return q
	}
	expr := "strpos(lower(unaccent(concat_ws(' ', " + strings.Join(columns, ", ") + "))), lower(unaccent(?))) > 0"
	return q.Where(expr, search)
}

// matchesSearch é a versão em memória de whereSearch, para projeções.
func matchesSearch(search string, values ...string) bool {
	search = strings.TrimSpace(search)
	if search == "" {
		return true
	}
	return strings.Contains(normalize(strings.Join(values, " ")), normalize(search))
}

// query lê um parâmetro de busca já sem espaços nas pontas.
func query(r *http.Request, key string) string {
	return strings.TrimSpace(r.URL.Query().Get(key))
}

func newID() string { return uuid.NewString() }
