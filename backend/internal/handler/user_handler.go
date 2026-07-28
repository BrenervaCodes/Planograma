package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/handler/dto"
	"planograma/backend/internal/platform"
	"planograma/backend/internal/service"
)

// UserHandler expoe a gestao de usuarios. Toda rota exige user:manage,
// declarada no registro em cmd/api.
type UserHandler struct {
	users *service.UserService
}

func NewUserHandler(users *service.UserService) *UserHandler {
	return &UserHandler{users: users}
}

// List devolve um **array puro**, nao um envelope {data, meta} — e o contrato que
// o base44Client do front consome hoje.
//
// store_ids nao vem preenchido aqui: seria uma query por linha. Quem precisa do
// escopo de um usuario le a resposta do PATCH.
func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) {
	users, err := h.users.List(r.Context())
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}

	out := make([]dto.AdminUser, 0, len(users))
	for _, u := range users {
		out = append(out, dto.AdminUserFrom(u, nil))
	}
	platform.WriteJSON(w, r, http.StatusOK, out)
}

// Patch altera role, escopo, status e lojas de um usuario.
func (h *UserHandler) Patch(w http.ResponseWriter, r *http.Request) {
	actor, ok := authz.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, derr.Unauthenticated("sessao ausente ou expirada"))
		return
	}

	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		// Id malformado e 404, nao 400: responder diferente para "uuid invalido" e
		// "uuid valido que nao existe" nao ajuda o cliente e ainda diferencia
		// respostas sem motivo.
		platform.WriteError(w, r, derr.NotFound("usuario nao encontrado").WithCause(err))
		return
	}

	var req dto.PatchUserRequest
	if err := platform.DecodeJSON(r, &req); err != nil {
		platform.WriteError(w, r, err)
		return
	}

	in := service.AdminUpdateInput{
		Role:           req.Role,
		ScopeAllStores: req.ScopeAllStores,
		Status:         req.Status,
	}
	if req.StoreIDs != nil {
		ids, err := parseUUIDs(*req.StoreIDs)
		if err != nil {
			platform.WriteError(w, r, err)
			return
		}
		in.StoreIDs = &ids
	}

	updated, storeIDs, err := h.users.UpdateAdmin(r.Context(), actor, targetID, in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, dto.AdminUserFrom(*updated, storeIDs))
}

// parseUUIDs converte a lista do JSON, apontando qual item esta malformado.
func parseUUIDs(raw []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(raw))
	var details []derr.Detail

	for _, s := range raw {
		id, err := uuid.Parse(s)
		if err != nil {
			details = append(details, derr.Detail{
				Field: "store_ids", Code: "invalid_uuid", Message: s,
			})
			continue
		}
		out = append(out, id)
	}
	if len(details) > 0 {
		return nil, derr.Validation("store_ids tem id malformado", details...)
	}
	return out, nil
}
