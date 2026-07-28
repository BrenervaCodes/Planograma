//go:build dev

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

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/middleware"
)

// Estes testes rodam so com `-tags dev` (`make test-dev`). No build default o arquivo
// nem compila, e o comportamento oposto e verificado por devauth_off_test.go.

// devFixture monta a cadeia real: DevAutoLogin -> Session -> handler.
type devFixture struct {
	*sessionFixture
	starter *fakeStarter
}

func newDevFixture(t *testing.T) *devFixture {
	t.Helper()
	f := newSessionFixture(t)
	return &devFixture{sessionFixture: f, starter: &fakeStarter{f: f}}
}

// call roda a cadeia e devolve a resposta e o ator que chegou ao handler.
func (d *devFixture) call(t *testing.T, email string, cookies ...*http.Cookie) (*httptest.ResponseRecorder, *authz.Actor) {
	t.Helper()

	var seen *authz.Actor
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a, ok := authz.ActorFrom(r.Context()); ok {
			seen = &a
		}
		w.WriteHeader(http.StatusOK)
	})

	chain := middleware.RequestID(
		middleware.DevAutoLogin(d.starter, middleware.DevAutoLoginOptions{
			Email: email, CookieSecure: false, Now: d.clock.now,
		})(
			middleware.Session(d.sessions, d.userStores, middleware.SessionOptions{
				TTL: 168 * time.Hour, Now: d.clock.now,
			})(handler),
		),
	)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/auth/me", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	chain.ServeHTTP(rec, req)
	return rec, seen
}

// Criterio de aceite: com -tags dev e a variavel preenchida, uma rota protegida
// responde 200 **sem cookie previo**.
func TestDevAutoLogin_AutenticaSemCookie(t *testing.T) {
	require.True(t, middleware.DevAutoLoginCompiled)

	d := newDevFixture(t)
	rec, actor := d.call(t, "ana@example.com")

	require.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, actor, "o ator tem que chegar ao handler")
	assert.Equal(t, d.userID, actor.UserID)

	// Trava 3: a resposta em que o bypass disparou fica marcada.
	assert.Equal(t, "ana@example.com", rec.Header().Get(middleware.HeaderDevAutoLogin))
}

// O bypass cria uma sessao **real** e injeta o cookie na requisicao, para o caminho
// seguido ser o mesmo de producao — nao injeta ator direto no contexto.
func TestDevAutoLogin_CriaSessaoRealNoBanco(t *testing.T) {
	d := newDevFixture(t)
	antes := d.sessions.Count()

	rec, _ := d.call(t, "ana@example.com")
	require.Equal(t, http.StatusOK, rec.Code)

	assert.Equal(t, antes+1, d.sessions.Count(), "uma linha nova em sessions")

	cookie := findCookie(rec, middleware.SessionCookieName)
	require.NotNil(t, cookie, "o cookie volta para o cliente")
	assert.NotEmpty(t, cookie.Value)
	assert.True(t, cookie.HttpOnly)

	// E o token do cookie resolve para a sessao criada.
	_, _, err := d.sessions.FindByTokenHashWithUser(t.Context(), crypto.HashToken(cookie.Value))
	assert.NoError(t, err)
}

// Sessao real sempre vence: com cookie valido, o bypass nao entra.
func TestDevAutoLogin_SessaoRealVence(t *testing.T) {
	d := newDevFixture(t)

	rec, actor := d.call(t, "ana@example.com",
		&http.Cookie{Name: middleware.SessionCookieName, Value: d.token})

	require.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, actor)
	assert.Empty(t, rec.Header().Get(middleware.HeaderDevAutoLogin),
		"login real nao carrega o header")
	assert.Zero(t, d.starter.started, "nenhuma sessao nova foi criada")
}

// Cookie invalido (expirado, ou de um banco recriado) nao pode travar o dev em 401
// para sempre: o bypass assume e substitui.
func TestDevAutoLogin_CookieInvalidoEhSubstituido(t *testing.T) {
	d := newDevFixture(t)

	rec, actor := d.call(t, "ana@example.com",
		&http.Cookie{Name: middleware.SessionCookieName, Value: "token-que-nao-existe"})

	require.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, actor)
	assert.Equal(t, 1, d.starter.started)
}

// O logout suspende o bypass. Sem isso ele recriaria a sessao na hora e a tela de
// login nunca apareceria.
func TestDevAutoLogin_RespeitaOOptOutDoLogout(t *testing.T) {
	d := newDevFixture(t)

	rec, actor := d.call(t, "ana@example.com",
		&http.Cookie{Name: middleware.DevOptOutCookie, Value: "1"})

	assert.Equal(t, http.StatusUnauthorized, rec.Code, "e a tela de login aparece")
	assert.Nil(t, actor)
	assert.Zero(t, d.starter.started)
}

func TestDevOptOutOnLogout_GravaOCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	middleware.DevOptOutOnLogout(rec, false)

	cookie := findCookie(rec, middleware.DevOptOutCookie)
	require.NotNil(t, cookie)
	assert.Equal(t, "1", cookie.Value)
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, int(time.Hour.Seconds()), cookie.MaxAge, "TTL de 1 h")
}

// Variavel vazia = desligado, mesmo com a tag compilada.
func TestDevAutoLogin_EmailVazioNaoAutentica(t *testing.T) {
	d := newDevFixture(t)

	rec, actor := d.call(t, "")

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Nil(t, actor)
	assert.Empty(t, rec.Header().Get(middleware.HeaderDevAutoLogin))
}

// E-mail que nao existe no banco nao cria usuario em silencio: a requisicao segue
// sem sessao e responde 401. (A config valida isso no boot; aqui e a rede de
// seguranca para o usuario ter sido apagado com o processo no ar.)
func TestDevAutoLogin_EmailInexistenteNaoCriaUsuario(t *testing.T) {
	d := newDevFixture(t)
	d.starter.failLookup = true

	rec, actor := d.call(t, "ninguem@example.com")

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Nil(t, actor)
	assert.Zero(t, d.starter.started)
}

// fakeStarter implementa o contrato do bypass usando os dublês da sessao.
type fakeStarter struct {
	f          *sessionFixture
	started    int
	failLookup bool
}

func (s *fakeStarter) UserIDByEmail(_ context.Context, _ string) (uuid.UUID, error) {
	if s.failLookup {
		return uuid.Nil, assertNotFound
	}
	return s.f.userID, nil
}

func (s *fakeStarter) StartSession(_ context.Context, userID uuid.UUID, _, _ string) (string, time.Time, error) {
	s.started++

	token, err := crypto.NewSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.f.clock.now()
	s.f.sessions.Put(entity.Session{
		ID: uuid.New(), UserID: userID, TokenHash: crypto.HashToken(token),
		ExpiresAt:         now.Add(168 * time.Hour),
		AbsoluteExpiresAt: now.Add(720 * time.Hour),
		LastUsedAt:        &now, CreatedAt: now,
	})
	return token, now.Add(168 * time.Hour), nil
}

func (s *fakeStarter) SessionValid(ctx context.Context, token string) bool {
	session, user, err := s.f.sessions.FindByTokenHashWithUser(ctx, crypto.HashToken(token))
	if err != nil {
		return false
	}
	return session.IsValidAt(s.f.clock.now()) && user.CanAuthenticate()
}

var assertNotFound = errNotFoundForTest{}

type errNotFoundForTest struct{}

func (errNotFoundForTest) Error() string { return "usuario nao encontrado" }
