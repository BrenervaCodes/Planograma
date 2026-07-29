package middleware

import (
	"net/http"
	"strings"
)

// corsAllowedMethods e corsAllowedHeaders sao fixos: a API so fala JSON e usa
// cookie de sessao.
var (
	corsAllowedMethods = strings.Join([]string{
		http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete, http.MethodOptions,
	}, ", ")
	corsAllowedHeaders = "Content-Type, " + HeaderRequestID

	// corsExposedHeaders sao os headers de RESPOSTA que o JavaScript da outra
	// origem consegue ler. Sem estar nesta lista, o header chega no navegador e o
	// fetch simplesmente nao o ve.
	//
	// Retry-After esta aqui porque nao e um header safelisted de CORS: sem
	// expor, o 429 chega ao frontend sem o tempo de espera e a unica mensagem
	// possivel e um "espere um pouco" vago.
	corsExposedHeaders = strings.Join([]string{HeaderRequestID, "Retry-After"}, ", ")
)

// corsMaxAge em segundos: quanto o navegador pode cachear o preflight.
const corsMaxAge = "600"

// CORS libera apenas as origens listadas em CORS_ALLOWED_ORIGINS.
//
// Nunca responde `Access-Control-Allow-Origin: *`: com Allow-Credentials: true o
// navegador rejeita o `*`, e mesmo que aceitasse, seria liberar o cookie de
// sessao para qualquer site. A origem volta ecoada, uma por vez, com
// `Vary: Origin` para o cache nao servir a resposta de uma origem para outra.
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[strings.TrimRight(o, "/")] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")

			// Vary sempre, inclusive quando a origem nao e permitida: a resposta
			// depende do header Origin de qualquer forma.
			w.Header().Add("Vary", "Origin")

			if origin == "" {
				// Requisicao sem Origin (curl, server-to-server) nao e CORS.
				next.ServeHTTP(w, r)
				return
			}

			if _, ok := allowed[strings.TrimRight(origin, "/")]; !ok {
				// Origem desconhecida: seguimos sem os headers de CORS e o
				// navegador bloqueia a leitura. Nao respondemos 403 — o preflight
				// nao carrega credencial e o erro certo e do lado do navegador.
				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")

			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", corsAllowedMethods)
				h.Set("Access-Control-Allow-Headers", corsAllowedHeaders)
				h.Set("Access-Control-Max-Age", corsMaxAge)
				h.Add("Vary", "Access-Control-Request-Method")
				h.Add("Vary", "Access-Control-Request-Headers")
				w.WriteHeader(http.StatusNoContent)
				return
			}

			h.Set("Access-Control-Expose-Headers", corsExposedHeaders)
			next.ServeHTTP(w, r)
		})
	}
}
