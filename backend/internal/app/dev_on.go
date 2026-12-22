//go:build dev

package app

import "net/http"

// devRoutes só existe em build com -tags dev (make run):
//   - GET /api/_dev/docs e /api/_dev/openapi.yaml: Swagger UI (dev_docs.go).
//   - POST /api/_dev/reset: apaga tudo e recria a demonstração. Os testes e2e
//     chamam antes de cada teste quando rodam contra a API real. Exige também
//     DEV_RESET=true.
func (a *API) devRoutes() []Route {
	routes := docsRoutes()
	if !a.opts.DevReset {
		return routes
	}
	return append(routes, Route{
		Method: http.MethodPost, Pattern: "/api/_dev/reset", Access: AccessPublic,
		Handle: func(w http.ResponseWriter, r *http.Request) error {
			if err := a.ResetDemo(r.Context()); err != nil {
				return internal("recriar demonstração", err)
			}
			return noContent(w)
		},
	})
}

// DevResetCompiled diz se o binário tem a rota de reset.
const DevResetCompiled = true
