//go:build dev

package app

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDevRoutes_DocsSempreResetSoComDevReset(t *testing.T) {
	keys := func(a *API) []string {
		var out []string
		for _, rt := range a.devRoutes() {
			out = append(out, rt.Method+" "+rt.Pattern)
		}
		return out
	}
	docs := []string{"GET /api/_dev/docs", "GET /api/_dev/openapi.yaml"}
	assert.Equal(t, docs, keys(&API{}))
	assert.Equal(t, append(docs, "POST /api/_dev/reset"), keys(&API{opts: Options{DevReset: true}}))
}

func TestDevDocs_PaginaComCSPDoSwagger(t *testing.T) {
	rec := httptest.NewRecorder()
	require.NoError(t, serveDocsPage(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/_dev/docs", nil)))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "text/html; charset=utf-8", rec.Header().Get("Content-Type"))
	body := rec.Body.String()
	assert.Contains(t, body, `integrity="`+swaggerUIScriptSRI+`"`)
	assert.Contains(t, body, `integrity="`+swaggerUIStyleSRI+`"`)
	assert.Contains(t, body, "<script>"+docsInitScript+"</script>")

	// A CSP libera o script inline pelo hash do texto que está na página.
	sum := sha256.Sum256([]byte(docsInitScript))
	csp := rec.Header().Get("Content-Security-Policy")
	assert.Contains(t, csp, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	assert.Contains(t, csp, "script-src "+swaggerUIBase+" ")
	assert.Contains(t, csp, "connect-src 'self'")
	assert.NotContains(t, csp, "unsafe")
}

func TestDevDocs_ServeOOpenAPIDoRepositorio(t *testing.T) {
	rec := httptest.NewRecorder()
	require.NoError(t, serveOpenAPISpec(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/_dev/openapi.yaml", nil)))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/yaml; charset=utf-8", rec.Header().Get("Content-Type"))
	assert.True(t, strings.HasPrefix(rec.Body.String(), "openapi: 3."), "não parece o docs/openapi.yaml")
}
