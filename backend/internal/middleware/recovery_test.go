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

	"planograma/backend/internal/middleware"
	"planograma/backend/internal/platform"
)

func TestRecovery_PanicVira500Generico(t *testing.T) {
	var buf bytes.Buffer
	base := zerolog.New(&buf).Level(zerolog.DebugLevel).With().Timestamp().Logger()

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(base))
	r.Use(middleware.Recovery)
	r.Get("/boom", func(_ http.ResponseWriter, _ *http.Request) {
		panic("senha do banco: dev_password")
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/boom", nil))

	require.Equal(t, http.StatusInternalServerError, rec.Code)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "INTERNAL_ERROR", body.Error.Code)
	assert.NotEmpty(t, body.Error.RequestID, "o request_id correlaciona a resposta com o log")

	// A mensagem do panic vai para o log, nunca para o cliente.
	assert.NotContains(t, rec.Body.String(), "dev_password")
	assert.Contains(t, buf.String(), "dev_password")
	assert.Contains(t, buf.String(), "panic")
}

// http.ErrAbortHandler e o jeito documentado de abortar uma resposta de
// proposito; engoli-lo mascara cancelamento normal como erro do servidor.
func TestRecovery_RepassaErrAbortHandler(t *testing.T) {
	h := middleware.Recovery(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	ctx := t.Context()

	assert.PanicsWithError(t, http.ErrAbortHandler.Error(), func() {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/x", nil))
	})
}

func TestRecovery_NaoInterfereNoCaminhoNormal(t *testing.T) {
	h := middleware.Recovery(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/x", nil))

	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.JSONEq(t, `{"ok":true}`, rec.Body.String())
}
