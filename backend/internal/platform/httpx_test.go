package platform_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/platform"
)

func requestWithID(t *testing.T, id string) *http.Request {
	t.Helper()
	ctx := platform.WithRequestID(t.Context(), id)
	return httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/stores/abc", nil)
}

// A tabela da F1: cada derr mapeia para exatamente um status e um codigo.
func TestWriteError_TabelaDeTraducao(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"validation", derr.Validation("campo invalido"), http.StatusBadRequest, "validation_error"},
		{"unauthenticated", derr.Unauthenticated("sem sessao"), http.StatusUnauthorized, "unauthorized"},
		{"forbidden", derr.Forbidden("sem permissao"), http.StatusForbidden, "forbidden"},
		{"not found", derr.NotFound("loja nao encontrada"), http.StatusNotFound, "not_found"},
		{"conflict", derr.Conflict("loja em uso"), http.StatusConflict, "conflict"},
		{"unprocessable", derr.Unprocessable("regra violada"), http.StatusUnprocessableEntity, "unprocessable_entity"},
		{"internal", derr.Internal("falhou", fmt.Errorf("boom")), http.StatusInternalServerError, "server_error"},
		{"erro nao classificado", fmt.Errorf("erro cru de driver"), http.StatusInternalServerError, "server_error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			platform.WriteError(rec, requestWithID(t, "req-1"), tt.err)

			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, "application/json; charset=utf-8", rec.Header().Get("Content-Type"))

			var body platform.ErrorBody
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, tt.wantCode, body.Error)
			assert.Equal(t, "req-1", body.RequestID)
			assert.NotEmpty(t, body.Message)
		})
	}
}

// 500 nunca vaza detalhe interno: o texto da causa fica no log, nao na resposta.
func TestWriteError_500NaoVazaDetalheInterno(t *testing.T) {
	secreto := "connection refused: postgres://planograma:dev_password@localhost:5432"

	for _, err := range []error{
		derr.Internal("falha ao abrir conexao", fmt.Errorf("%s", secreto)),
		fmt.Errorf("%s", secreto),
		fmt.Errorf("envolvido: %w", fmt.Errorf("%s", secreto)),
	} {
		rec := httptest.NewRecorder()
		platform.WriteError(rec, requestWithID(t, "req-2"), err)

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.NotContains(t, rec.Body.String(), secreto)
		assert.NotContains(t, rec.Body.String(), "dev_password")
		assert.NotContains(t, rec.Body.String(), "postgres")
	}
}

// Um derr envolvido com %w continua sendo classificado pelo Kind. Sem isso,
// qualquer service que anota o erro com contexto derrubaria a resposta para 500.
func TestWriteError_ErroEnvolvidoPreservaKind(t *testing.T) {
	err := fmt.Errorf("service.CreateStore: %w", derr.NotFound("loja nao encontrada"))

	rec := httptest.NewRecorder()
	platform.WriteError(rec, requestWithID(t, "req-3"), err)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestWriteError_DetailsVaoNaResposta(t *testing.T) {
	err := derr.Conflict("3 planogramas usam esta loja",
		derr.Detail{Field: "planograms", Code: "in_use", Count: 3})

	rec := httptest.NewRecorder()
	platform.WriteError(rec, requestWithID(t, "req-4"), err)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))

	require.Len(t, body.Details, 1)
	assert.Equal(t, "planograms", body.Details[0].Field)
	assert.Equal(t, "in_use", body.Details[0].Code)
	assert.Equal(t, int64(3), body.Details[0].Count)
}

func TestWriteJSON_204NaoTemCorpo(t *testing.T) {
	rec := httptest.NewRecorder()
	platform.WriteJSON(rec, requestWithID(t, "req-5"), http.StatusNoContent, map[string]string{"a": "b"})

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, rec.Body.String())
}

func TestWriteJSON_SerializaPayload(t *testing.T) {
	rec := httptest.NewRecorder()
	platform.WriteJSON(rec, requestWithID(t, "req-6"), http.StatusCreated, map[string]any{"status": "ok"})

	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.JSONEq(t, `{"status":"ok"}`, rec.Body.String())
}
