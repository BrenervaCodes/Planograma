package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/platform"
	"planograma/backend/internal/service"
)

// ResourceHandler expoe o CRUD de um recurso.
//
// Sobre a validacao de formato: o §F4 sugere `validator/v10` aqui, mas ele nao
// compõe com o PATCH baseado em `map[string]json.RawMessage` que o mesmo §F4
// especifica — tags de struct nao distinguem "chave ausente" de "null explicito".
// A validacao de formato e feita por `platform.BuildChanges`, dirigida pelo Spec, e
// entrega o mesmo contrato: 400 com um `details` por campo. Ver DECISIONS.md.
type ResourceHandler[T any] struct {
	svc *service.ResourceService[T]
}

func NewResourceHandler[T any](svc *service.ResourceService[T]) *ResourceHandler[T] {
	return &ResourceHandler[T]{svc: svc}
}

// List devolve um **array puro**, nao um envelope {data, meta} — e o que o
// base44Client do front consome hoje.
func (h *ResourceHandler[T]) List(w http.ResponseWriter, r *http.Request) {
	actor, ok := authz.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, errNoActor())
		return
	}

	query, err := platform.ParseListQuery(r.URL.Query(), h.svc.Spec())
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}

	rows, err := h.svc.List(r.Context(), actor, query)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, rows)
}

func (h *ResourceHandler[T]) Get(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorAndID(w, r)
	if !ok {
		return
	}

	row, err := h.svc.Get(r.Context(), actor, id)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, row)
}

func (h *ResourceHandler[T]) Create(w http.ResponseWriter, r *http.Request) {
	actor, ok := authz.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, errNoActor())
		return
	}

	raw, err := platform.DecodeBody(r)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}

	changes, err := platform.BuildChanges(raw, h.svc.Spec(), false)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}

	created, err := h.svc.Create(r.Context(), actor, changes)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusCreated, created)
}

// Patch tem semantica de merge: chave ausente nao mexe no campo, `null` explicito
// apaga.
func (h *ResourceHandler[T]) Patch(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorAndID(w, r)
	if !ok {
		return
	}

	raw, err := platform.DecodeBody(r)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}

	changes, err := platform.BuildChanges(raw, h.svc.Spec(), true)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}

	updated, err := h.svc.Update(r.Context(), actor, id, changes)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, updated)
}

// Delete faz soft delete, ou 409 com a contagem se houver dependencia.
func (h *ResourceHandler[T]) Delete(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.actorAndID(w, r)
	if !ok {
		return
	}

	if err := h.svc.Delete(r.Context(), actor, id); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusNoContent, nil)
}

// actorAndID resolve ator e id do path, escrevendo a resposta de erro quando falha.
func (h *ResourceHandler[T]) actorAndID(w http.ResponseWriter, r *http.Request) (authz.Actor, uuid.UUID, bool) {
	actor, ok := authz.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, errNoActor())
		return authz.Actor{}, uuid.Nil, false
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		// Id malformado e 404, igual a um uuid valido que nao existe: diferenciar nao
		// ajuda o cliente e entrega informacao sobre o formato interno.
		platform.WriteError(w, r,
			derr.NotFound(h.svc.Spec().NotFound).WithCause(err))
		return authz.Actor{}, uuid.Nil, false
	}
	return actor, id, true
}

func errNoActor() error {
	return derr.Unauthenticated("sessao ausente ou expirada")
}
