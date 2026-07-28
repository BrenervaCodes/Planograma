package service

import (
	"context"
	"strconv"

	"github.com/google/uuid"
	"github.com/rs/zerolog"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
)

// PlanogramService e o CRUD de planogramas.
type PlanogramService = ResourceService[entity.Planogram]

// NewPlanogramService monta o service.
//
// Recebe os repositories de loja e equipamento porque a invariante precisa ir ao
// banco: `store_id` e `equipment_id` tem que **existir** e estar no **escopo de quem
// chama**. Sem a checagem de escopo, um editor com acesso a uma loja criaria
// planograma em outra so escolhendo o uuid.
func NewPlanogramService(
	repo repository.ResourceRepository[entity.Planogram],
	stores repository.ResourceRepository[entity.Store],
	equipment repository.ResourceRepository[entity.Equipment],
	log zerolog.Logger,
) *PlanogramService {
	return NewResourceService(
		repo, entity.PlanogramSpec, planogramInvariant(stores, equipment), log)
}

// planogramInvariant valida FKs e o shape minimo do layout_data.
func planogramInvariant(
	stores repository.ResourceRepository[entity.Store],
	equipment repository.ResourceRepository[entity.Equipment],
) Invariant[entity.Planogram] {
	return func(
		ctx context.Context, actor authz.Actor,
		changes entity.Changes, _ *entity.Planogram,
	) error {
		var details []derr.Detail

		// A FK do banco garante existencia; o que ela **nao** garante e escopo. Um
		// store_id valido de uma loja que o ator nao alcanca passaria pela FK e
		// criaria dado fora do escopo.
		if id, ok := uuidFrom(changes, "store_id"); ok {
			detail, err := checkInScope(ctx, actor, stores, id, "store_id", "loja")
			if err != nil {
				return err
			}
			details = appendIf(details, detail)
		}
		if id, ok := uuidFrom(changes, "equipment_id"); ok {
			detail, err := checkInScope(ctx, actor, equipment, id, "equipment_id", "equipamento")
			if err != nil {
				return err
			}
			details = appendIf(details, detail)
		}

		details = append(details, validateLayout(changes)...)
		details = appendNonNegative(details, changes, "total_products", "total_products")
		details = appendNonNegative(details, changes, "space_utilization", "space_utilization")

		return unprocessableIf(details, "dados do planograma incoerentes")
	}
}

// checkInScope confere existencia e escopo. O erro de infraestrutura sobe; a
// ausencia vira detail de 422.
func checkInScope[T any](
	ctx context.Context, actor authz.Actor,
	repo repository.ResourceRepository[T], id uuid.UUID, field, label string,
) (*derr.Detail, error) {
	ok, err := repo.ExistsInScope(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		// Mesma mensagem para "nao existe" e "fora do escopo": diferenciar diria ao
		// ator que a loja existe, so nao e dele.
		return &derr.Detail{
			Field: field, Code: "not_found",
			Message: label + " inexistente ou fora do seu escopo",
		}, nil
	}
	return nil, nil
}

// validateLayout confere o shape **minimo** do layout_data: um objeto com `bays`
// entre 1 e 6 e `shelves` como array de `{id, height, products[]}`.
//
// Regra fisica — transbordo, peso por prateleira, facing minimo, empilhamento —
// continua fora de escopo (§10): sao decisoes de dominio ainda abertas, e validar
// agora seria escolher por antecipacao.
func validateLayout(changes entity.Changes) []derr.Detail {
	raw, present := changes["layout_data"]
	if !present || raw == nil {
		return nil
	}

	layout, ok := raw.(entity.JSONObject)
	if !ok {
		return []derr.Detail{{
			Field: "layout_data", Code: "invalid", Message: "esperava um objeto",
		}}
	}
	// Layout vazio e valido: e o estado de um planograma recem-criado.
	if len(layout) == 0 {
		return nil
	}

	var details []derr.Detail

	if bays, exists := layout["bays"]; exists {
		// Todo numero vindo de JSON chega como float64.
		n, isNumber := bays.(float64)
		switch {
		case !isNumber:
			details = append(details, derr.Detail{
				Field: "layout_data.bays", Code: "invalid", Message: "esperava um numero",
			})
		case n != float64(int(n)):
			details = append(details, derr.Detail{
				Field: "layout_data.bays", Code: "invalid", Message: "esperava um inteiro",
			})
		case int(n) < entity.MinBays || int(n) > entity.MaxBays:
			details = append(details, derr.Detail{
				Field: "layout_data.bays", Code: "out_of_range",
				Message: "precisa estar entre 1 e 6",
			})
		}
	}

	if shelves, exists := layout["shelves"]; exists {
		details = append(details, validateShelves(shelves)...)
	}

	return details
}

func validateShelves(raw any) []derr.Detail {
	list, ok := raw.([]any)
	if !ok {
		return []derr.Detail{{
			Field: "layout_data.shelves", Code: "invalid", Message: "esperava um array",
		}}
	}

	var details []derr.Detail
	for i, item := range list {
		shelf, isObject := item.(map[string]any)
		if !isObject {
			details = append(details, derr.Detail{
				Field: shelfField(i, ""), Code: "invalid", Message: "esperava um objeto",
			})
			continue
		}

		if _, has := shelf["id"]; !has {
			details = append(details, derr.Detail{
				Field: shelfField(i, "id"), Code: "required", Message: "campo obrigatorio",
			})
		}
		if height, has := shelf["height"]; has {
			if _, isNumber := height.(float64); !isNumber {
				details = append(details, derr.Detail{
					Field: shelfField(i, "height"), Code: "invalid", Message: "esperava um numero",
				})
			}
		}
		if products, has := shelf["products"]; has {
			if _, isArray := products.([]any); !isArray {
				details = append(details, derr.Detail{
					Field: shelfField(i, "products"), Code: "invalid", Message: "esperava um array",
				})
			}
		}
	}
	return details
}

func shelfField(index int, sub string) string {
	base := "layout_data.shelves[" + strconv.Itoa(index) + "]"
	if sub == "" {
		return base
	}
	return base + "." + sub
}

func uuidFrom(changes entity.Changes, field string) (uuid.UUID, bool) {
	v, ok := changes[field]
	if !ok || v == nil {
		return uuid.Nil, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok
}
