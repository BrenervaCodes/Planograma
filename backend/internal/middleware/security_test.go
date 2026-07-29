package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/middleware"
)

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

func TestSecurityHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	middleware.SecurityHeaders(okHandler()).ServeHTTP(
		rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil))

	h := rec.Header()
	assert.Equal(t, "nosniff", h.Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", h.Get("X-Frame-Options"))
	assert.Equal(t, "strict-origin-when-cross-origin", h.Get("Referrer-Policy"))
	assert.Equal(t,
		"default-src 'self'; img-src 'self' data: blob:; object-src 'none'; frame-ancestors 'none'",
		h.Get("Content-Security-Policy"))

	// X-XSS-Protection e obsoleto e em versoes antigas do Chrome o filtro chegou a
	// criar vulnerabilidade. O CSP e o controle que vale.
	assert.Empty(t, h.Get("X-XSS-Protection"))
}

func TestCORS_OrigemPermitida(t *testing.T) {
	h := middleware.CORS([]string{"http://localhost:5173"})(okHandler())

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/auth/me", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	h.ServeHTTP(rec, req)

	assert.Equal(t, "http://localhost:5173", rec.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "true", rec.Header().Get("Access-Control-Allow-Credentials"))
	assert.Contains(t, rec.Header().Values("Vary"), "Origin")
}

// Retry-After nao e um header safelisted de CORS: se nao estiver no
// Expose-Headers, ele chega no navegador e o fetch da outra origem nao o le. O
// frontend perde o tempo de espera do 429 e so consegue dizer "espere um pouco".
func TestCORS_ExpoeRetryAfter(t *testing.T) {
	h := middleware.CORS([]string{"http://localhost:5173"})(okHandler())

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/login", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	h.ServeHTTP(rec, req)

	exposed := rec.Header().Get("Access-Control-Expose-Headers")
	assert.Contains(t, exposed, "Retry-After", "sem isto o 429 chega sem o tempo de espera")
	assert.Contains(t, exposed, middleware.HeaderRequestID, "o request id continua legivel")
}

// Nunca `*`: com Allow-Credentials o navegador rejeita o curinga, e mesmo que
// aceitasse seria liberar o cookie de sessao para qualquer site.
func TestCORS_NuncaCuringa(t *testing.T) {
	h := middleware.CORS([]string{"http://localhost:5173"})(okHandler())

	for _, origin := range []string{"http://localhost:5173", "https://evil.example", ""} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		h.ServeHTTP(rec, req)

		assert.NotEqual(t, "*", rec.Header().Get("Access-Control-Allow-Origin"),
			"origem %q", origin)
	}
}

func TestCORS_OrigemDesconhecidaNaoRecebeHeader(t *testing.T) {
	h := middleware.CORS([]string{"http://localhost:5173"})(okHandler())

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil)
	req.Header.Set("Origin", "https://evil.example")
	h.ServeHTTP(rec, req)

	assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
	assert.Empty(t, rec.Header().Get("Access-Control-Allow-Credentials"))
	// Vary continua: a resposta depende do Origin de qualquer forma, e sem isso um
	// cache serviria a resposta de uma origem para outra.
	assert.Contains(t, rec.Header().Values("Vary"), "Origin")
}

func TestCORS_Preflight(t *testing.T) {
	h := middleware.CORS([]string{"http://localhost:5173"})(okHandler())

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, "/api/auth/login", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code)
	assert.Contains(t, rec.Header().Get("Access-Control-Allow-Methods"), http.MethodPost)
	assert.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "Content-Type")
	assert.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), middleware.HeaderRequestID)
	assert.Equal(t, "true", rec.Header().Get("Access-Control-Allow-Credentials"))
}

// Requisicao sem Origin (curl, server-to-server) nao e CORS e passa direto.
func TestCORS_SemOrigemPassaDireto(t *testing.T) {
	called := false
	h := middleware.CORS([]string{"http://localhost:5173"})(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil))

	assert.True(t, called)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
}

func TestCORS_IgnoraBarraFinal(t *testing.T) {
	h := middleware.CORS([]string{"http://localhost:5173/"})(okHandler())

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	h.ServeHTTP(rec, req)

	assert.Equal(t, "http://localhost:5173", rec.Header().Get("Access-Control-Allow-Origin"))
}
