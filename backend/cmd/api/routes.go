package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/handler"
	"planograma/backend/internal/middleware"
)

// routeAuth diz se a rota exige sessao.
type routeAuth int

const (
	authPublic routeAuth = iota
	authSession
)

// route e uma rota da API, como **dado**.
//
// A tabela existe para haver uma fonte unica de verdade sobre quem exige sessao e
// quem exige permissao. Sem isso, a garantia de que "toda rota mutante declara
// RequirePerm" seria uma promessa em code review; com ela, e um teste
// (routes_test.go) que varre a tabela e falha quando alguem esquece.
type route struct {
	method  string
	pattern string
	auth    routeAuth

	// perm vazio significa "nao exige permissao". So e legitimo em rota de
	// leitura ou nas rotas de autenticacao, onde a credencial *e* o corpo.
	perm authz.Perm

	// authRateLimit aplica RATE_LIMIT_AUTH, alem do limite global.
	authRateLimit bool

	// skipGlobalRateLimit tira a rota do RATE_LIMIT_GLOBAL. Vale so para os
	// probes: um health barrado por 429 e lido como servico morto.
	skipGlobalRateLimit bool

	handler http.HandlerFunc
}

// routeTable e a tabela completa. Recebe os handlers para os testes conseguirem
// montar a tabela sem banco — eles inspecionam metadado, nao chamam handler.
//
// allowOpenRegistration = false **omite** a rota de auto-registro, em vez de
// registra-la e responder 404 no handler. Assim a resposta e byte a byte a mesma
// de qualquer caminho inexistente: um 404 "especial" ainda revelaria que a rota
// existe, que e justamente o que o §F3.1 quer evitar ao pedir 404 em vez de 403.
func routeTable(
	health *handler.HealthHandler,
	auth *handler.AuthHandler,
	users *handler.UserHandler,
	allowOpenRegistration bool,
) []route {
	routes := []route{
		// Operacionais: publicos e fora do rate limit.
		{method: http.MethodGet, pattern: "/api/health", auth: authPublic, skipGlobalRateLimit: true, handler: health.Health},
		{method: http.MethodGet, pattern: "/api/ready", auth: authPublic, skipGlobalRateLimit: true, handler: health.Ready},
		{method: http.MethodGet, pattern: "/api/version", auth: authPublic, skipGlobalRateLimit: true, handler: health.Version},

		// Autenticacao. Register e login sao mutantes e nao declaram perm de
		// proposito: a credencial vem no corpo, e exigir permissao para se
		// autenticar seria circular. Logout e change-password agem sobre a
		// propria sessao de quem chama — nao ha o que autorizar alem de ter sessao.
		{method: http.MethodPost, pattern: "/api/auth/login", auth: authPublic, authRateLimit: true, handler: auth.Login},
		{method: http.MethodPost, pattern: "/api/auth/logout", auth: authSession, handler: auth.Logout},
		{method: http.MethodGet, pattern: "/api/auth/me", auth: authSession, handler: auth.Me},
		{method: http.MethodPost, pattern: "/api/auth/change-password", auth: authSession, handler: auth.ChangePassword},

		// Gestao de usuarios.
		{method: http.MethodGet, pattern: "/api/users", auth: authSession, perm: authz.UserManage, handler: users.List},
		{method: http.MethodPost, pattern: "/api/users", auth: authSession, perm: authz.UserManage, handler: users.Create},
		{method: http.MethodPatch, pattern: "/api/users/{id}", auth: authSession, perm: authz.UserManage, handler: users.Patch},
	}

	if allowOpenRegistration {
		routes = append(routes, route{
			method: http.MethodPost, pattern: "/api/auth/register",
			auth: authPublic, authRateLimit: true, handler: auth.Register,
		})
	}
	return routes
}

// authExemptMutations sao as rotas mutantes que legitimamente nao declaram
// permissao. Ficam listadas aqui, e nao como excecao solta no teste, para
// acrescentar uma exigir uma justificativa escrita.
//
//nolint:gosec // G101: sao caminhos de rota e justificativas, nao credenciais
var authExemptMutations = map[string]string{
	"POST /api/auth/register":        "credencial vem no corpo; exigir permissao para se registrar seria circular",
	"POST /api/auth/login":           "idem register",
	"POST /api/auth/logout":          "age so sobre a sessao de quem chama",
	"POST /api/auth/change-password": "age so sobre a senha de quem chama",
}

// routeDeps sao os middlewares que o mount aplica por rota.
type routeDeps struct {
	globalLimiter  *middleware.Limiter
	authLimiter    *middleware.Limiter
	requireSession func(http.Handler) http.Handler
}

// mount registra a tabela no router, montando a cadeia de cada rota.
func mount(r chi.Router, routes []route, deps routeDeps) {
	for _, rt := range routes {
		var chain chi.Middlewares

		if !rt.skipGlobalRateLimit {
			chain = append(chain, middleware.RateLimit(deps.globalLimiter, "global"))
		}
		if rt.authRateLimit {
			chain = append(chain, middleware.RateLimit(deps.authLimiter, "auth"))
		}
		if rt.auth == authSession {
			chain = append(chain, deps.requireSession)
		}
		// Depois de requireSession, sempre: sem ator no contexto o RequirePerm
		// responderia 401 em vez de 403, e a ordem inversa esconderia isso.
		if rt.perm != "" {
			chain = append(chain, middleware.RequirePerm(rt.perm))
		}

		r.With(chain...).Method(rt.method, rt.pattern, rt.handler)
	}
}

// isMutating diz se o metodo altera estado.
func isMutating(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}
