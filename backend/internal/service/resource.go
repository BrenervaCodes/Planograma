package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/rs/zerolog"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

// Invariant valida a regra de **negocio** de um recurso, depois de o handler ja ter
// validado formato.
//
// current e o estado atual (nil no POST). Serve para as regras que dependem de
// campo nao presente no PATCH: um PATCH so com `min_facing` precisa comparar com o
// `max_facing` que ja esta gravado.
//
// Recebe ctx e actor porque algumas invariantes precisam ir ao banco: o planograma
// valida que store_id e equipment_id existem **e** estao no escopo de quem chama.
type Invariant[T any] func(ctx context.Context, actor authz.Actor, changes entity.Changes, current *T) error

// ResourceService e o CRUD comum de stores, equipment e products.
//
// A divisao de responsabilidade: o handler valida **formato** (tipo, tamanho,
// campo desconhecido) e devolve 400; o service valida **invariante de negocio** e
// devolve 422. A regra de negocio mora aqui, nao no handler.
type ResourceService[T any] struct {
	repo      repository.ResourceRepository[T]
	spec      entity.Spec
	invariant Invariant[T]
	log       zerolog.Logger
}

func NewResourceService[T any](
	repo repository.ResourceRepository[T],
	spec entity.Spec,
	invariant Invariant[T],
	log zerolog.Logger,
) *ResourceService[T] {
	return &ResourceService[T]{repo: repo, spec: spec, invariant: invariant, log: log}
}

// Spec expoe a definicao, que o handler usa para validar formato e ordenacao.
func (s *ResourceService[T]) Spec() entity.Spec { return s.spec }

func (s *ResourceService[T]) List(ctx context.Context, actor authz.Actor, q entity.ListQuery) ([]T, error) {
	return s.repo.List(ctx, actor, q)
}

func (s *ResourceService[T]) Get(ctx context.Context, actor authz.Actor, id uuid.UUID) (*T, error) {
	return s.repo.Get(ctx, actor, id)
}

func (s *ResourceService[T]) Create(ctx context.Context, actor authz.Actor, changes entity.Changes) (*T, error) {
	if s.invariant != nil {
		if err := s.invariant(ctx, actor, changes, nil); err != nil {
			return nil, err
		}
	}

	created, err := s.repo.Create(ctx, actor, changes)
	if err != nil {
		return nil, err
	}
	s.log.Info().
		Str("resource", s.spec.Name).
		Str("actor_id", actor.UserID.String()).
		Strs("fields", changes.Columns()).
		Msg("recurso criado")
	return created, nil
}

func (s *ResourceService[T]) Update(
	ctx context.Context, actor authz.Actor, id uuid.UUID, changes entity.Changes,
) (*T, error) {
	// Carrega o estado atual antes de validar: a invariante precisa do valor que
	// **nao** veio no PATCH. Isso tambem transforma "id inexistente ou fora do
	// escopo" em 404 antes de qualquer escrita.
	current, err := s.repo.Get(ctx, actor, id)
	if err != nil {
		return nil, err
	}

	if s.invariant != nil {
		if err := s.invariant(ctx, actor, changes, current); err != nil {
			return nil, err
		}
	}

	updated, err := s.repo.Update(ctx, actor, id, changes)
	if err != nil {
		return nil, err
	}
	s.log.Info().
		Str("resource", s.spec.Name).
		Str("actor_id", actor.UserID.String()).
		Str("id", id.String()).
		Strs("fields", changes.Columns()).
		Msg("recurso atualizado")
	return updated, nil
}

func (s *ResourceService[T]) Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error {
	if err := s.repo.Delete(ctx, actor, id); err != nil {
		return err
	}
	s.log.Info().
		Str("resource", s.spec.Name).
		Str("actor_id", actor.UserID.String()).
		Str("id", id.String()).
		Msg("recurso removido")
	return nil
}
