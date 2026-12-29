package app

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// Principal é quem está autenticado na requisição.
type Principal struct {
	UserID          uuid.UUID
	Name            string
	Email           string
	SessionID       uuid.UUID
	ActiveCompanyID *string
}

// Scope é o contexto de uma rota de empresa: quem chama, em qual empresa, com
// quais permissões e com quais lojas selecionadas no workspace (`storeId`
// repetido na URL; vazio = todas).
type Scope struct {
	Principal   Principal
	CompanyID   string
	Role        string
	Permissions []string
	StoreIDs    []string
}

// Can diz se o vínculo tem todas as permissões.
func (s *Scope) Can(perms ...string) bool {
	for _, p := range perms {
		if !slices.Contains(s.Permissions, p) {
			return false
		}
	}
	return true
}

// Require devolve 403 quando falta alguma permissão. Para checagens que
// dependem da requisição (ex.: filtro por projeto exige PROJECT_VIEW).
func (s *Scope) Require(perms ...string) error {
	if !s.Can(perms...) {
		return errForbidden()
	}
	return nil
}

// InStores reproduz inStores() do mock: sem seleção, tudo passa; com seleção,
// basta um dos ids pertencer a ela.
func (s *Scope) InStores(ids ...string) bool {
	if len(s.StoreIDs) == 0 {
		return true
	}
	for _, id := range ids {
		if slices.Contains(s.StoreIDs, id) {
			return true
		}
	}
	return false
}

type ctxKey int

const (
	principalKey ctxKey = iota
	scopeKey
)

func withPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

func principalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey).(Principal)
	return p, ok
}

func withScope(ctx context.Context, s *Scope) context.Context {
	return context.WithValue(ctx, scopeKey, s)
}

// scopeFrom devolve o escopo da rota de empresa. Só é chamado em handlers
// montados com AccessCompany, onde o middleware garante o valor.
func scopeFrom(ctx context.Context) *Scope {
	s, _ := ctx.Value(scopeKey).(*Scope)
	if s == nil {
		panic("app: scopeFrom fora de uma rota de empresa")
	}
	return s
}

// JSON guarda T em uma coluna JSONB.
type JSON[T any] struct {
	V T
}

func NewJSON[T any](v T) JSON[T] { return JSON[T]{V: v} }

// GormDataType faz o GORM tratar JSON[T] como coluna (jsonb), não como struct
// embutida.
func (JSON[T]) GormDataType() string { return "jsonb" }

// Value grava T como JSON. Um valor que serializa como `null` (ponteiro ou
// slice nil) vira NULL no banco: para colunas NOT NULL, use slice vazia.
func (j JSON[T]) Value() (driver.Value, error) {
	data, err := json.Marshal(j.V)
	if err != nil {
		return nil, err
	}
	if string(data) == "null" {
		return nil, nil
	}
	return string(data), nil
}

func (j *JSON[T]) Scan(src any) error {
	var data []byte
	switch v := src.(type) {
	case nil:
		var zero T
		j.V = zero
		return nil
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		return fmt.Errorf("JSON: tipo de origem %T não suportado", src)
	}
	return json.Unmarshal(data, &j.V)
}

func (j JSON[T]) MarshalJSON() ([]byte, error) { return json.Marshal(j.V) }

func (j *JSON[T]) UnmarshalJSON(data []byte) error { return json.Unmarshal(data, &j.V) }

var errNoRows = errors.New("nenhum registro")
