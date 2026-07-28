package platform_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/platform"
)

type loginBody struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func postJSON(t *testing.T, body string) *http.Request {
	t.Helper()
	return httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, "/api/auth/login", strings.NewReader(body))
}

func TestDecodeJSON(t *testing.T) {
	var dst loginBody
	require.NoError(t, platform.DecodeJSON(
		postJSON(t, `{"email":"ana@example.com","password":"senha_com_12_ou_mais"}`), &dst))

	assert.Equal(t, "ana@example.com", dst.Email)
	assert.Equal(t, "senha_com_12_ou_mais", dst.Password)
}

func TestDecodeJSON_Erros(t *testing.T) {
	tests := map[string]string{
		"json malformado":        `{"email": `,
		"corpo vazio":            ``,
		"tipo errado":            `{"email": 123}`,
		"campo desconhecido":     `{"e_mail": "ana@example.com"}`,
		"dois objetos":           `{"email":"a@b.com"}{"email":"c@d.com"}`,
		"array em vez de objeto": `[{"email":"a@b.com"}]`,
	}

	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			var dst loginBody
			err := platform.DecodeJSON(postJSON(t, body), &dst)

			require.Error(t, err)
			assert.True(t, errors.Is(err, derr.ErrValidation), "tem que virar 400")
		})
	}
}

// Um typo no nome do campo tem que ser erro, nao silencio: sem
// DisallowUnknownFields, `e_mail` viraria "e-mail vazio" e a mensagem apontaria
// para o lugar errado.
func TestDecodeJSON_CampoDesconhecidoNaoPassaEmSilencio(t *testing.T) {
	var dst loginBody
	err := platform.DecodeJSON(postJSON(t, `{"email":"a@b.com","passwrod":"x"}`), &dst)
	require.Error(t, err)
	assert.True(t, errors.Is(err, derr.ErrValidation))
}

// O corte do MaxBytesReader vira 413, nao um 400 que faz parecer json invalido.
func TestDecodeJSON_CorpoGrandeVira413(t *testing.T) {
	const limit = 64

	big := `{"email":"` + strings.Repeat("a", 500) + `@example.com"}`
	req := postJSON(t, big)
	rec := httptest.NewRecorder()
	req.Body = http.MaxBytesReader(rec, req.Body, limit)

	var dst loginBody
	err := platform.DecodeJSON(req, &dst)
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	assert.Equal(t, derr.KindPayloadTooLarge, de.Kind)

	require.NotEmpty(t, de.Details)
	assert.Equal(t, int64(limit), de.Details[0].Count)
}

func TestDecodeJSON_DetalheDoTipoApontaOCampo(t *testing.T) {
	var dst loginBody
	err := platform.DecodeJSON(postJSON(t, `{"email": {"nested": true}}`), &dst)
	require.Error(t, err)

	var de *derr.Error
	require.True(t, errors.As(err, &de))
	require.NotEmpty(t, de.Details)
	assert.Equal(t, "email", de.Details[0].Field)
	assert.Equal(t, "invalid_type", de.Details[0].Code)
}

// O erro de decode nunca leva o conteudo do corpo para a resposta — o corpo pode
// ser exatamente a senha que o cliente mandou.
func TestDecodeJSON_ErroNaoEcoaOCorpo(t *testing.T) {
	const segredo = "senha_secreta_do_usuario"

	var dst loginBody
	err := platform.DecodeJSON(postJSON(t, `{"password":"`+segredo+`", "lixo`), &dst)
	require.Error(t, err)

	rec := httptest.NewRecorder()
	platform.WriteError(rec, postJSON(t, ""), err)
	assert.NotContains(t, rec.Body.String(), segredo)
}
