//go:build integration

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/storage"
	"planograma/backend/internal/testsupport/pgtest"
)

// Testes de integração: a API inteira sobre o Postgres de teste, com os dados
// de demonstração. Rode com `make test-int` (precisa de `make up`).
//
// Modelo para os módulos: suba com newTestAPI, entre com login e chame as rotas
// com do/doJSON, conferindo status, código de erro e corpo como o frontend lê.

const testPepper = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

type testAPI struct {
	*API
	server *httptest.Server
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	db := pgtest.Reset(t)
	hasher, err := crypto.NewHasher(testPepper)
	require.NoError(t, err)
	files, err := storage.NewFS(t.TempDir())
	require.NoError(t, err)
	api := New(db, zerolog.Nop(), hasher, files, Options{
		SessionTTL:         time.Hour,
		SessionAbsoluteTTL: 24 * time.Hour,
		MaxUploadBytes:     5 << 20,
		ImportDelay:        20 * time.Millisecond,
		RevealTokens:       false,
	})
	require.NoError(t, api.SeedDemo(context.Background()))

	r := chi.NewRouter()
	api.Mount(r, MountDeps{JSONBodyLimit: 1 << 20})
	ctx, cancel := context.WithCancel(context.Background())
	api.Start(ctx)
	server := httptest.NewServer(r)
	t.Cleanup(func() {
		cancel()
		server.Close()
	})
	return &testAPI{API: api, server: server}
}

// client é um navegador mínimo: guarda cookies e envia X-Company-Id.
type client struct {
	t       *testing.T
	base    string
	http    *http.Client
	company string
}

func (ta *testAPI) client(t *testing.T) *client {
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &client{t: t, base: ta.server.URL, http: &http.Client{Jar: jar}}
}

// login entra com a senha da demonstração e ativa a empresa inicial.
func (ta *testAPI) login(t *testing.T, email string) *client {
	t.Helper()
	c := ta.client(t)
	var session SessionPayload
	status := c.doJSON(http.MethodPost, "/api/auth/login", map[string]string{"email": email, "password": DemoPassword}, &session)
	require.Equal(t, http.StatusOK, status, "login de %s", email)
	if session.ActiveCompanyID != nil {
		c.company = *session.ActiveCompanyID
	}
	return c
}

// do envia a requisição e devolve status e corpo. body pode ser nil, []byte
// (enviado cru) ou qualquer valor serializável em JSON.
func (c *client) do(method, path string, body any) (int, []byte) {
	c.t.Helper()
	var reader io.Reader
	contentType := ""
	switch b := body.(type) {
	case nil:
	case []byte:
		reader = bytes.NewReader(b)
		contentType = "application/json"
	default:
		data, err := json.Marshal(b)
		require.NoError(c.t, err)
		reader = bytes.NewReader(data)
		contentType = "application/json"
	}
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.base+path, reader)
	require.NoError(c.t, err)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.company != "" {
		req.Header.Set("X-Company-Id", c.company)
	}
	return c.send(req)
}

func (c *client) send(req *http.Request) (int, []byte) {
	c.t.Helper()
	resp, err := c.http.Do(req)
	require.NoError(c.t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(c.t, err)
	return resp.StatusCode, data
}

// doJSON é do + decodificação do corpo em out (quando out não é nil e há corpo).
func (c *client) doJSON(method, path string, body, out any) int {
	c.t.Helper()
	status, data := c.do(method, path, body)
	if out != nil && len(data) > 0 && status < 300 {
		require.NoError(c.t, json.Unmarshal(data, out), "corpo: %s", data)
	}
	return status
}

// errorCode lê error.code do envelope de erro.
func errorCode(t *testing.T, data []byte) string {
	t.Helper()
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(data, &body), "corpo: %s", data)
	require.NotEmpty(t, body.Error.Message, "erro sem mensagem: %s", data)
	return body.Error.Code
}

func contains2(haystack []string, needle string) bool {
	for _, item := range haystack {
		if strings.EqualFold(item, needle) {
			return true
		}
	}
	return false
}
