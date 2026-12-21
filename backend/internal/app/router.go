package app

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"planograma/backend/internal/middleware"
	"planograma/backend/internal/platform"
)

// Access diz o que a rota exige antes do handler.
type Access int

const (
	// AccessPublic não exige sessão (login, desafios, health).
	AccessPublic Access = iota
	// AccessSession exige sessão válida (logout, troca de empresa).
	AccessSession
	// AccessCompany exige sessão, X-Company-Id igual à empresa ativa e as
	// permissões de Perms. É o padrão de todo recurso operacional.
	AccessCompany
)

// Route é uma rota da API como dado: a tabela permite um teste garantir que
// toda rota mutante de empresa declara permissão (router_test.go).
type Route struct {
	Method  string
	Pattern string
	Access  Access
	// Perms são exigidas todas. Vazio só é aceito em leitura, ou em escrita
	// listada em permissionExempt.
	Perms []string
	// AuthLimit aplica RATE_LIMIT_AUTH (rotas que verificam credencial).
	AuthLimit bool
	// MaxBody sobrescreve o limite de corpo (0 = MAX_JSON_BODY_BYTES).
	MaxBody int64
	Handle  HandlerFunc
}

// permissionExempt são as rotas mutantes de empresa que não exigem permissão,
// cada uma com o motivo. Reproduzem os mocks.
var permissionExempt = map[string]string{
	"PATCH /api/notifications/read-all":  "notificações são da empresa ativa; o mock exige só o vínculo",
	"PATCH /api/notifications/{id}/read": "idem read-all",
}

// Routes devolve a tabela completa, módulo por módulo.
func (a *API) Routes() []Route {
	var routes []Route
	for _, group := range [][]Route{
		a.authRoutes(),
		a.workspaceRoutes(),
		a.operationsRoutes(),
		a.catalogRoutes(),
		a.importRoutes(),
		a.queryRoutes(),
		a.planningRoutes(),
		a.approvalRoutes(),
		a.devRoutes(),
	} {
		routes = append(routes, group...)
	}
	return routes
}

// MountDeps são os middlewares de infraestrutura aplicados por rota.
type MountDeps struct {
	GlobalLimiter *middleware.Limiter
	AuthLimiter   *middleware.Limiter
	JSONBodyLimit int64
}

// Mount registra a tabela no router.
func (a *API) Mount(r chi.Router, deps MountDeps) {
	for _, rt := range a.Routes() {
		var chain chi.Middlewares

		limit := rt.MaxBody
		if limit == 0 {
			limit = deps.JSONBodyLimit
		}
		chain = append(chain, middleware.BodyLimit(limit))
		if deps.GlobalLimiter != nil {
			chain = append(chain, middleware.RateLimit(deps.GlobalLimiter, "global"))
		}
		if rt.AuthLimit && deps.AuthLimiter != nil {
			chain = append(chain, middleware.RateLimit(deps.AuthLimiter, "auth"))
		}
		if rt.Access >= AccessSession {
			chain = append(chain, a.requireSession)
		}
		if rt.Access == AccessCompany {
			chain = append(chain, a.requireCompany(rt.Perms))
		}

		r.With(chain...).Method(rt.Method, rt.Pattern, adapt(rt.Handle))
	}
}

func adapt(h HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			platform.WriteError(w, r, err)
		}
	}
}

func get(pattern string, perms []string, h HandlerFunc) Route {
	return Route{Method: http.MethodGet, Pattern: "/api" + pattern, Access: AccessCompany, Perms: perms, Handle: h}
}

func post(pattern string, perms []string, h HandlerFunc) Route {
	return Route{Method: http.MethodPost, Pattern: "/api" + pattern, Access: AccessCompany, Perms: perms, Handle: h}
}

func patch(pattern string, perms []string, h HandlerFunc) Route {
	return Route{Method: http.MethodPatch, Pattern: "/api" + pattern, Access: AccessCompany, Perms: perms, Handle: h}
}

func put(pattern string, perms []string, h HandlerFunc) Route {
	return Route{Method: http.MethodPut, Pattern: "/api" + pattern, Access: AccessCompany, Perms: perms, Handle: h}
}

func del(pattern string, perms []string, h HandlerFunc) Route {
	return Route{Method: http.MethodDelete, Pattern: "/api" + pattern, Access: AccessCompany, Perms: perms, Handle: h}
}

func perms(p ...string) []string { return p }
