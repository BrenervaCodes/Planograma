package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/handler/dto"
	"planograma/backend/internal/middleware"
	"planograma/backend/internal/platform"
	"planograma/backend/internal/service"
)

// UserHandler expoe a gestao de usuarios. Toda rota exige user:manage,
// declarada no registro em cmd/api.
type UserHandler struct {
	users *service.UserService
	// credLimiter aplica RATE_LIMIT_AUTH por usuario no POST. Ver Create.
	credLimiter *middleware.Limiter
}

func NewUserHandler(users *service.UserService, credLimiter *middleware.Limiter) *UserHandler {
	return &UserHandler{users: users, credLimiter: credLimiter}
}

// Create cria um usuario com a role definida pelo admin.
func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor, ok := authz.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, derr.Unauthenticated("sessao ausente ou expirada"))
		return
	}

	// Esta rota roda Argon2: 64 MiB e ~100 ms por chamada. Sem limite, um laco
	// aqui derruba o processo por memoria muito antes de o limite global de
	// 600/min reclamar. A chave e o usuario, nao o IP: um admin legitimo atras de
	// NAT nao deve gastar o orcamento de outro.
	if !h.allow(w, r, "user:"+actor.UserID.String()) {
		return
	}

	var req dto.CreateUserRequest
	if err := platform.DecodeJSON(r, &req); err != nil {
		platform.WriteError(w, r, err)
		return
	}

	in := service.CreateInput{
		Name:           req.Name,
		Email:          req.Email,
		Password:       req.Password,
		Role:           req.Role,
		ScopeAllStores: req.ScopeAllStores,
	}
	if req.StoreIDs != nil {
		ids, err := parseUUIDs(*req.StoreIDs)
		if err != nil {
			platform.WriteError(w, r, err)
			return
		}
		in.StoreIDs = &ids
	}

	created, storeIDs, err := h.users.Create(r.Context(), actor, in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusCreated, dto.AdminUserFrom(*created, storeIDs))
}

func (h *UserHandler) allow(w http.ResponseWriter, r *http.Request, key string) bool {
	if h.credLimiter == nil {
		return true
	}
	d := h.credLimiter.Allow("auth:" + key)
	middleware.WriteRateLimitHeaders(w, d)
	if !d.Allowed {
		platform.WriteError(w, r, middleware.TooManyRequests(d))
		return false
	}
	return true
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
