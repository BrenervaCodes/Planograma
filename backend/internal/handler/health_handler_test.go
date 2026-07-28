package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/handler"
)

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), "corpo: %s", rec.Body.String())
	return body
}

// /health e liveness: 200 enquanto o processo responde, sem tocar o banco. Se
// caisse junto com o Postgres, um orquestrador reiniciaria a API por um problema
// que nao esta nela.
func TestHealth_NaoTocaODependencia(t *testing.T) {
	pingCalled := false
	h := handler.NewHealthHandler(func(context.Context) error {
		pingCalled = true
		return errors.New("banco fora do ar")
	}, handler.BuildInfo{Version: "test"})

	rec := httptest.NewRecorder()
	h.Health(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "ok", decode(t, rec)["status"])
	assert.False(t, pingCalled, "/health nao deve chamar o banco")
}

func TestReady_BancoNoAr(t *testing.T) {
	h := handler.NewHealthHandler(func(context.Context) error { return nil },
		handler.BuildInfo{Version: "test"})

	rec := httptest.NewRecorder()
	h.Ready(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/ready", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	body := decode(t, rec)
	assert.Equal(t, "ok", body["status"])
	assert.Equal(t, "up", body["database"])
}

// Criterio de aceite da F1: parar o Postgres deixa /ready em 503 e /health em 200.
func TestReady_BancoFora(t *testing.T) {
	h := handler.NewHealthHandler(
		func(context.Context) error { return errors.New("dial tcp 127.0.0.1:5432: connect: connection refused") },
		handler.BuildInfo{Version: "test"})

	rec := httptest.NewRecorder()
	h.Ready(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/ready", nil))

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	body := decode(t, rec)
	assert.Equal(t, "unavailable", body["status"])
	assert.Equal(t, "down", body["database"])
	// O motivo tecnico fica no log, nao na resposta publica.
	assert.NotContains(t, rec.Body.String(), "connection refused")
}

func TestVersion(t *testing.T) {
	h := handler.NewHealthHandler(func(context.Context) error { return nil },
		handler.BuildInfo{Version: "1.2.3", Commit: "abc123", CommitDate: "2026-07-28T00:00:00Z"})

	rec := httptest.NewRecorder()
	h.Version(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/version", nil))

	require.Equal(t, http.StatusOK, rec.Code)

	var body handler.BuildInfo
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "1.2.3", body.Version)
	assert.Equal(t, "abc123", body.Commit)

	// Nao expoe versao do Go nem do sistema: e informacao de fingerprint.
	assert.NotContains(t, rec.Body.String(), "go1.")
}
