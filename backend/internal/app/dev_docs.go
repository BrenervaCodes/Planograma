//go:build dev

package app

import (
	"crypto/sha256"
	"encoding/base64"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
)

// Swagger UI de desenvolvimento: GET /api/_dev/docs mostra docs/openapi.yaml,
// servido em GET /api/_dev/openapi.yaml. Só existe com -tags dev (make run), e o
// build de entrega não usa a tag (cmd/api/build_test.go).
//
// A página fica na mesma origem da API, então o "Try it out" usa o cookie de
// sessão: POST /auth/login primeiro, depois X-Company-Id nas rotas de empresa.
// Pelo proxy do Vite (modo API) o mesmo caminho funciona.

// A versão fica fixa e cada arquivo leva SRI. Os hashes são dos arquivos do
// pacote npm swagger-ui-dist, que são idênticos aos servidos pela CDN.
const (
	swaggerUIBase      = "https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.36.0/"
	swaggerUIScriptSRI = "sha384-fUpRgC19yPykTqzdrUbdAg8NTiu16NEKf9U12J+IJWCg8/1mEI8f2+PEIz60Wyd+"
	swaggerUIStyleSRI  = "sha384-z/AtSaOHGn5MJ5auAHXUypohywlIWLBZo1jeGmhdpVIbCnFhxAH92cwdV41oyINc"
)

// docsInitScript é o único script inline. A CSP o libera pelo hash, calculado a
// partir deste mesmo texto. validatorUrl nulo: sem ele, o Swagger UI manda a URL
// do documento para o validador público em validator.swagger.io.
const docsInitScript = `window.ui = SwaggerUIBundle({
  url: "/api/_dev/openapi.yaml",
  dom_id: "#swagger-ui",
  deepLinking: true,
  tryItOutEnabled: true,
  displayRequestDuration: true,
  withCredentials: true,
  validatorUrl: null
});`

const docsPage = `<!doctype html>
<html lang="pt-BR">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Prateleira API · Swagger (desenvolvimento)</title>
<link rel="stylesheet" href="` + swaggerUIBase + `swagger-ui.css" integrity="` + swaggerUIStyleSRI + `" crossorigin="anonymous">
</head>
<body>
<div id="swagger-ui"></div>
<script src="` + swaggerUIBase + `swagger-ui-bundle.js" integrity="` + swaggerUIScriptSRI + `" crossorigin="anonymous"></script>
<script>` + docsInitScript + `</script>
</body>
</html>
`

// docsCSP substitui a CSP padrão (default-src 'self') só nesta página: o Swagger
// UI vem da CDN e o script inline entra pelo hash.
var docsCSP = func() string {
	sum := sha256.Sum256([]byte(docsInitScript))
	return "default-src 'none'; " +
		"script-src " + swaggerUIBase + " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'; " +
		"style-src " + swaggerUIBase + "; " +
		"img-src 'self' data:; " +
		"connect-src 'self'; " +
		"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}()

func docsRoutes() []Route {
	return []Route{
		{Method: http.MethodGet, Pattern: "/api/_dev/docs", Access: AccessPublic, Handle: serveDocsPage},
		{Method: http.MethodGet, Pattern: "/api/_dev/openapi.yaml", Access: AccessPublic, Handle: serveOpenAPISpec},
	}
}

func serveDocsPage(w http.ResponseWriter, _ *http.Request) error {
	h := w.Header()
	h.Set("Content-Security-Policy", docsCSP)
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(docsPage))
	return nil
}

// serveOpenAPISpec lê o arquivo a cada pedido: uma edição no documento aparece
// ao recarregar a página, sem reiniciar a API.
func serveOpenAPISpec(w http.ResponseWriter, _ *http.Request) error {
	path, err := openAPISpecPath()
	if err != nil {
		return errNotFound("OPENAPI_NOT_FOUND", "docs/openapi.yaml não foi encontrado a partir do diretório da API.")
	}
	spec, err := os.ReadFile(path) //nolint:gosec // G304: caminho fixo, achado por openAPISpecPath
	if err != nil {
		return internal("ler docs/openapi.yaml", err)
	}
	h := w.Header()
	h.Set("Content-Type", "application/yaml; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write(spec)
	return nil
}

// openAPISpecPath procura docs/openapi.yaml subindo a partir do diretório de
// trabalho: make run roda em backend/ e go test no diretório do pacote.
func openAPISpecPath() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for range 4 {
		path := filepath.Join(dir, "docs", "openapi.yaml")
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fs.ErrNotExist
}
