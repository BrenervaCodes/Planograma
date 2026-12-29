package platform_test

import (
	"context"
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
		{"validation", derr.Validation("campo invalido"), http.StatusBadRequest, "VALIDATION_ERROR"},
		{"unauthenticated", derr.Unauthenticated("sem sessao"), http.StatusUnauthorized, "UNAUTHENTICATED"},
		{"forbidden", derr.Forbidden("sem permissao"), http.StatusForbidden, "FORBIDDEN"},
		{"not found", derr.NotFound("loja nao encontrada"), http.StatusNotFound, "NOT_FOUND"},
		{"conflict", derr.Conflict("loja em uso"), http.StatusConflict, "CONFLICT"},
		{"unprocessable", derr.Unprocessable("regra violada"), http.StatusUnprocessableEntity, "UNPROCESSABLE"},
		{"internal", derr.Internal("falhou", fmt.Errorf("boom")), http.StatusInternalServerError, "INTERNAL_ERROR"},
		{"erro nao classificado", fmt.Errorf("erro cru de driver"), http.StatusInternalServerError, "INTERNAL_ERROR"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			platform.WriteError(rec, requestWithID(t, "req-1"), tt.err)

			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, "application/json; charset=utf-8", rec.Header().Get("Content-Type"))

			var body platform.ErrorBody
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, tt.wantCode, body.Error.Code)
			assert.Equal(t, "req-1", body.Error.RequestID)
			assert.NotEmpty(t, body.Error.Message)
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

	require.Len(t, body.Error.Details, 1)
	assert.Equal(t, "planograms", body.Error.Details[0].Field)
	assert.Equal(t, "in_use", body.Error.Details[0].Code)
	assert.Equal(t, int64(3), body.Error.Details[0].Count)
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

// O navegador cancela consultas ao trocar de tela. O cancelamento chega ao
// handler como context.Canceled (envolvido pelo driver ou pelo derr) e não pode
// virar 500 nem log de erro.
func TestWriteError_CancelamentoDoClienteNaoE500(t *testing.T) {
	for _, err := range []error{
		context.Canceled,
		fmt.Errorf("buscar lojas: %w", context.Canceled),
		derr.Internal("listar registros", fmt.Errorf("pgx: %w", context.Canceled)),
	} {
		rec := httptest.NewRecorder()
		platform.WriteError(rec, requestWithID(t, "req-c"), err)

		assert.Equal(t, platform.StatusClientClosedRequest, rec.Code)
		var body platform.ErrorBody
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "CLIENT_CLOSED_REQUEST", body.Error.Code)
	}
}
