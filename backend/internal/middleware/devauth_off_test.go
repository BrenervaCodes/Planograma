//go:build !dev

package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/middleware"
)

// Trava 4 do §F7: **este** e o teste que roda no build default (o mesmo que o CI e o
// `make build` produzem).
//
// Com DEV_AUTO_LOGIN preenchido, uma rota protegida sem cookie **tem** que responder
// 401. Se este teste falhar, o binario de producao autentica sem credencial.
func TestDevAutoLogin_SemTagNaoAutentica(t *testing.T) {
	require.False(t, middleware.DevAutoLoginCompiled,
		"este teste so vale no build sem -tags dev")

	f := newSessionFixture(t)
	starter := &spyStarter{userID: f.userID}

	// Bypass "ligado" pela config, com um e-mail que existe no banco.
	devAuto := middleware.DevAutoLogin(starter, middleware.DevAutoLoginOptions{
		Email:        "dev@planograma.local",
		CookieSecure: false,
		Now:          f.clock.now,
	})

	protegida := middleware.Session(f.sessions, f.userStores, middleware.SessionOptions{
		TTL: 168 * time.Hour, Now: f.clock.now,
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/auth/me", nil)
	middleware.RequestID(devAuto(protegida)).ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code,
		"sem -tags dev, DEV_AUTO_LOGIN nao pode autenticar ninguem")
	assert.Empty(t, rec.Header().Get(middleware.HeaderDevAutoLogin))
	assert.Zero(t, starter.calls, "o bypass nem chega a consultar o usuario")
}

// O logout nao grava o cookie de opt-out num binario de producao: sem bypass, nao ha
// o que suspender.
func TestDevOptOutOnLogout_SemTagNaoGravaCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	middleware.DevOptOutOnLogout(rec, false)

	assert.Nil(t, findCookie(rec, middleware.DevOptOutCookie))
	assert.Empty(t, rec.Result().Cookies()) //nolint:bodyclose // ResponseRecorder nao abre corpo
}

// spyStarter conta as chamadas, para o teste provar que o no-op nem consulta o banco.
type spyStarter struct {
	userID uuid.UUID
	calls  int
	token  string
}

func (s *spyStarter) UserIDByEmail(_ context.Context, _ string) (uuid.UUID, error) {
	s.calls++
	return s.userID, nil
}

func (s *spyStarter) StartSession(_ context.Context, _ uuid.UUID, _, _ string) (string, time.Time, error) {
	s.calls++
	return s.token, time.Now().Add(time.Hour), nil
}

func (s *spyStarter) SessionValid(_ context.Context, _ string) bool {
	s.calls++
	return false
}
