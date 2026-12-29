package middleware_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/platform"

	"planograma/backend/internal/middleware"
)

// logLine roda uma requisicao pela cadeia RequestID -> Logger e devolve a linha
// de log JSON decodificada.
func logLine(t *testing.T, method, target string, register func(chi.Router)) map[string]any {
	t.Helper()

	var buf bytes.Buffer
	base := zerolog.New(&buf).Level(zerolog.DebugLevel).With().Timestamp().Logger()

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(base))
	register(r)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, target, nil))

	var line map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &line), "log: %s", buf.String())
	return line
}

// Criterio de aceite da F1: log em JSON com request_id.
func TestLogger_LinhaTemCamposObrigatorios(t *testing.T) {
	line := logLine(t, http.MethodGet, "/api/health", func(r chi.Router) {
		r.Get("/api/health", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})

	for _, field := range []string{"time", "level", "message", "request_id", "method", "route", "status", "duration_ms", "ip"} {
		assert.Contains(t, line, field, "a linha de log deve ter %s", field)
	}
	assert.Equal(t, "info", line["level"])
	assert.Equal(t, "request", line["message"])
	assert.Equal(t, float64(http.StatusOK), line["status"])
	assert.NotEmpty(t, line["request_id"])
}

// O log registra o padrao da rota, nao a URL com o id concreto. A URL crua
// transforma cada requisicao em uma serie de log distinta, inutil para agregar.
func TestLogger_RegistraPadraoDaRotaNaoAURL(t *testing.T) {
	line := logLine(t, http.MethodGet, "/api/stores/9f1c2d3e", func(r chi.Router) {
		r.Get("/api/stores/{id}", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})

	assert.Equal(t, "/api/stores/{id}", line["route"])
	assert.NotContains(t, line["route"], "9f1c2d3e")
}

// 4xx e erro do cliente. Registrar como `error` faz o alerta de erro perder o
// significado de "o servidor quebrou".
func TestLogger_NivelPorFaixaDeStatus(t *testing.T) {
	tests := []struct {
		status    int
		wantLevel string
	}{
		{http.StatusOK, "info"},
		{http.StatusNoContent, "info"},
		{http.StatusBadRequest, "warn"},
		{http.StatusUnauthorized, "warn"},
		{http.StatusNotFound, "warn"},
		{http.StatusTooManyRequests, "warn"},
		{platform.StatusClientClosedRequest, "info"},
		{http.StatusInternalServerError, "error"},
		{http.StatusServiceUnavailable, "error"},
	}

	for _, tt := range tests {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			line := logLine(t, http.MethodGet, "/x", func(r chi.Router) {
				r.Get("/x", func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(tt.status)
				})
			})
			assert.Equal(t, tt.wantLevel, line["level"])
		})
	}
}

func TestLogger_RotaNaoEncontrada(t *testing.T) {
	line := logLine(t, http.MethodGet, "/api/inexistente", func(r chi.Router) {
		r.Get("/api/health", func(w http.ResponseWriter, _ *http.Request) {})
	})

	assert.Equal(t, "unmatched", line["route"])
	assert.Equal(t, "warn", line["level"])
}

// Requisicao anonima nao inventa user_id. O campo entra na F2, com a sessao.
func TestLogger_SemUserIDQuandoAnonimo(t *testing.T) {
	line := logLine(t, http.MethodGet, "/api/health", func(r chi.Router) {
		r.Get("/api/health", func(w http.ResponseWriter, _ *http.Request) {})
	})

	assert.NotContains(t, line, "user_id")
}
