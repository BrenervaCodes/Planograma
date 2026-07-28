package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/middleware"
	"planograma/backend/internal/platform"
)

// captureRequestID devolve um handler que grava o request_id visto no contexto.
func captureRequestID(seen *string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seen = platform.RequestID(r.Context())
		w.WriteHeader(http.StatusOK)
	})
}

func TestRequestID_GeraQuandoClienteNaoManda(t *testing.T) {
	var seen string
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil)

	middleware.RequestID(captureRequestID(&seen)).ServeHTTP(rec, req)

	require.NotEmpty(t, seen)
	_, err := uuid.Parse(seen)
	assert.NoError(t, err, "o id gerado deve ser um UUID")
	assert.Equal(t, seen, rec.Header().Get(middleware.HeaderRequestID), "o id sempre volta no header")
}

func TestRequestID_ReaproveitaODoCliente(t *testing.T) {
	var seen string
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil)
	req.Header.Set(middleware.HeaderRequestID, "trace-abc_123.4")

	middleware.RequestID(captureRequestID(&seen)).ServeHTTP(rec, req)

	assert.Equal(t, "trace-abc_123.4", seen)
	assert.Equal(t, "trace-abc_123.4", rec.Header().Get(middleware.HeaderRequestID))
}

// Um id do cliente com CRLF vira injecao de header na resposta e quebra de linha
// no log. Nesses casos o middleware descarta e gera o proprio.
func TestRequestID_DescartaValorPerigoso(t *testing.T) {
	tests := map[string]string{
		"crlf":            "abc\r\nX-Injetado: sim",
		"newline":         "abc\ndef",
		"espaco":          "abc def",
		"caractere solto": "abc;drop",
		"longo demais":    strings.Repeat("a", 65),
	}

	for name, malicioso := range tests {
		t.Run(name, func(t *testing.T) {
			var seen string
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil)
			req.Header.Set(middleware.HeaderRequestID, malicioso)

			middleware.RequestID(captureRequestID(&seen)).ServeHTTP(rec, req)

			assert.NotEqual(t, malicioso, seen)
			_, err := uuid.Parse(seen)
			assert.NoError(t, err, "deve cair no UUID gerado")
			assert.NotContains(t, rec.Header().Get(middleware.HeaderRequestID), "\n")
			assert.NotContains(t, rec.Header().Get(middleware.HeaderRequestID), "\r")
		})
	}
}

// Um id de exatamente 64 caracteres validos ainda e aceito.
func TestRequestID_AceitaLimiteDeTamanho(t *testing.T) {
	id := strings.Repeat("a", 64)

	var seen string
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil)
	req.Header.Set(middleware.HeaderRequestID, id)

	middleware.RequestID(captureRequestID(&seen)).ServeHTTP(rec, req)

	assert.Equal(t, id, seen)
}
