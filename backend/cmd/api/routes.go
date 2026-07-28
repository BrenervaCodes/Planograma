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

	// maxBodyBytes sobrescreve o limite de corpo da rota. 0 = MAX_JSON_BODY_BYTES.
	// O upload precisa de MAX_UPLOAD_BYTES: com o limite de JSON (1 MB) valendo para
	// tudo, um arquivo de 2 MB seria cortado em 1 MB e o 413 apareceria pelo motivo
	// errado.
	maxBodyBytes int64

	handler http.HandlerFunc
}

// crudHandler e o que um recurso CRUD precisa expor. O ResourceHandler generico
// satisfaz isto para qualquer entidade.
type crudHandler interface {
	List(http.ResponseWriter, *http.Request)
	Get(http.ResponseWriter, *http.Request)
	Create(http.ResponseWriter, *http.Request)
	Patch(http.ResponseWriter, *http.Request)
	Delete(http.ResponseWriter, *http.Request)
}

// handlers agrupa tudo que a tabela de rotas precisa.
type handlers struct {
	health     *handler.HealthHandler
	auth       *handler.AuthHandler
	users      *handler.UserHandler
	files      *handler.FileHandler
	stores     crudHandler
	equipment  crudHandler
	products   crudHandler
	planograms crudHandler
}

// crudRoutes gera as cinco rotas de um recurso, com a permissao de leitura nos GET
// e a de escrita nas mutantes.
//
// Gerado em vez de escrito cinco vezes por entidade: quinze rotas a mao sao quinze
// chances de esquecer uma permissao, e e exatamente o que o teste da tabela existe
// para pegar.
func crudRoutes(path string, read, write authz.Perm, h crudHandler) []route {
	return []route{
		{method: http.MethodGet, pattern: path, auth: authSession, perm: read, handler: h.List},
		{method: http.MethodGet, pattern: path + "/{id}", auth: authSession, perm: read, handler: h.Get},
		{method: http.MethodPost, pattern: path, auth: authSession, perm: write, handler: h.Create},
		{method: http.MethodPatch, pattern: path + "/{id}", auth: authSession, perm: write, handler: h.Patch},
		{method: http.MethodDelete, pattern: path + "/{id}", auth: authSession, perm: write, handler: h.Delete},
	}
}

// routeTable e a tabela completa. Recebe os handlers para os testes conseguirem
// montar a tabela sem banco — eles inspecionam metadado, nao chamam handler.
//
// allowOpenRegistration = false **omite** a rota de auto-registro, em vez de
// registra-la e responder 404 no handler. Assim a resposta e byte a byte a mesma
// de qualquer caminho inexistente: um 404 "especial" ainda revelaria que a rota
// existe, que e justamente o que o §F3.1 quer evitar ao pedir 404 em vez de 403.
func routeTable(h handlers, allowOpenRegistration bool, maxUploadBytes int64) []route {
	health, auth, users := h.health, h.auth, h.users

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

	// Dominio. Equipment e products sao catalogo global; stores e o recurso
	// escopado por loja (ver entity.StoreSpec.ScopeColumn).
	routes = append(routes, crudRoutes("/api/stores", authz.StoreRead, authz.StoreWrite, h.stores)...)
	routes = append(routes, crudRoutes("/api/equipment", authz.EquipRead, authz.EquipWrite, h.equipment)...)
	routes = append(routes, crudRoutes("/api/products", authz.ProductRead, authz.ProductWrite, h.products)...)
	routes = append(routes, crudRoutes("/api/planograms", authz.PlanoRead, authz.PlanoWrite, h.planograms)...)

	// Arquivos. O GET nao declara permissao: qualquer sessao le, porque a foto de um
	// produto tem que abrir para quem enxerga o produto. O DELETE exige file:write e,
	// alem disso, ser o dono (ou admin) — a checagem de dono mora no service.
	routes = append(routes,
		route{
			method: http.MethodPost, pattern: "/api/files", auth: authSession,
			perm: authz.FileWrite, maxBodyBytes: maxUploadBytes, handler: h.files.Create,
		},
		route{
			method: http.MethodGet, pattern: "/api/files/{id}", auth: authSession,
			handler: h.files.Get,
		},
		route{
			method: http.MethodDelete, pattern: "/api/files/{id}", auth: authSession,
			perm: authz.FileWrite, handler: h.files.Delete,
		},
	)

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
	// devAutoLogin e o bypass de DEV_AUTO_LOGIN, ou um no-op no build de producao.
	devAutoLogin func(http.Handler) http.Handler
	// jsonBodyLimit e o limite default de corpo, usado por toda rota que nao pede
	// outro.
	jsonBodyLimit int64
}

// mount registra a tabela no router, montando a cadeia de cada rota.
func mount(r chi.Router, routes []route, deps routeDeps) {
	for _, rt := range routes {
		var chain chi.Middlewares

		// Limite de corpo por rota, e nao global: e o que permite o upload aceitar
		// MAX_UPLOAD_BYTES enquanto o resto da API fica em MAX_JSON_BODY_BYTES.
		limit := rt.maxBodyBytes
		if limit == 0 {
			limit = deps.jsonBodyLimit
		}
		chain = append(chain, middleware.BodyLimit(limit))

		if !rt.skipGlobalRateLimit {
			chain = append(chain, middleware.RateLimit(deps.globalLimiter, "global"))
		}
		if rt.authRateLimit {
			chain = append(chain, middleware.RateLimit(deps.authLimiter, "auth"))
		}
		if rt.auth == authSession {
			// O bypass entra so nas rotas que exigem sessao, e imediatamente antes
			// do middleware de sessao.
			//
			// Fora daqui ele nao faz sentido e faz mal: em `/api/auth/login` criaria
			// uma sessao a cada tentativa e marcaria um login **real** com o header
			// `X-Dev-Auto-Login`, que e justamente o que o criterio de aceite proibe.
			if deps.devAutoLogin != nil {
				chain = append(chain, deps.devAutoLogin)
			}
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
