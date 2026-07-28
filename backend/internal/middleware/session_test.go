package middleware_test

import (
	"encoding/json"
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
	"planograma/backend/internal/platform"
	"planograma/backend/internal/testsupport"
)

type sessionFixture struct {
	users      *testsupport.UserRepo
	sessions   *testsupport.SessionRepo
	userStores *testsupport.UserStoreRepo
	clock      *clock
	userID     uuid.UUID
	token      string
	session    entity.Session
}

// newSessionFixture monta um usuario ativo com uma sessao valida.
func newSessionFixture(t *testing.T) *sessionFixture {
	t.Helper()

	c := newClock()
	users := testsupport.NewUserRepo()
	sessions := testsupport.NewSessionRepo(users)
	userStores := testsupport.NewUserStoreRepo()

	userID := uuid.New()
	users.Put(entity.User{
		ID: userID, Name: "Ana", Email: "ana@example.com",
		PasswordHash: "$argon2id$irrelevante",
		Role:         authz.RoleEditor, ScopeAllStores: true,
		Status: entity.UserStatusActive, CreatedAt: c.now(), UpdatedAt: c.now(),
	})

	token, err := crypto.NewSessionToken()
	require.NoError(t, err)

	lastUsed := c.now()
	session := entity.Session{
		ID: uuid.New(), UserID: userID, TokenHash: crypto.HashToken(token),
		ExpiresAt:         c.now().Add(168 * time.Hour),
		AbsoluteExpiresAt: c.now().Add(720 * time.Hour),
		LastUsedAt:        &lastUsed, CreatedAt: c.now(),
	}
	sessions.Put(session)

	return &sessionFixture{
		users: users, sessions: sessions, userStores: userStores, clock: c,
		userID: userID, token: token, session: session,
	}
}

// call roda a cadeia RequestID -> Session -> handler que reporta o ator.
func (f *sessionFixture) call(t *testing.T, cookieValue string) (*httptest.ResponseRecorder, *authz.Actor) {
	t.Helper()

	var seen *authz.Actor
	protected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a, ok := authz.ActorFrom(r.Context()); ok {
			seen = &a
		}
		platform.WriteJSON(w, r, http.StatusOK, map[string]string{
			"user_id":    platform.UserID(r.Context()),
			"session_id": platform.SessionID(r.Context()),
		})
	})

	h := middleware.RequestID(middleware.Session(f.sessions, f.userStores, middleware.SessionOptions{
		TTL: 168 * time.Hour, CookieSecure: false, Now: f.clock.now,
	})(protected))

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/auth/me", nil)
	if cookieValue != "" {
		req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: cookieValue})
	}
	h.ServeHTTP(rec, req)
	return rec, seen
}

func TestSession_CookieValidoInjetaOAtor(t *testing.T) {
	f := newSessionFixture(t)

	rec, actor := f.call(t, f.token)

	require.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, actor)
	assert.Equal(t, f.userID, actor.UserID)
	assert.Equal(t, "ana@example.com", actor.Email)
	assert.Equal(t, authz.RoleEditor, actor.Role)
	assert.True(t, actor.ScopeAllStores)

	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, f.userID.String(), body["user_id"], "o logger precisa do user_id no contexto")
	assert.Equal(t, f.session.ID.String(), body["session_id"])
}

// Criterio de aceite da F2: sem cookie, 401.
func TestSession_SemCookie401(t *testing.T) {
	f := newSessionFixture(t)

	rec, actor := f.call(t, "")

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Nil(t, actor)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "unauthorized", body.Error)
}

func TestSession_TokenDesconhecido401ELimpaCookie(t *testing.T) {
	f := newSessionFixture(t)

	rec, actor := f.call(t, "token-que-nunca-existiu")

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Nil(t, actor)
	assertCookieCleared(t, rec)
}

// Um token que casa por prefixo nao vale: a busca e pelo sha256 exato.
func TestSession_PrefixoDoTokenNaoVale(t *testing.T) {
	f := newSessionFixture(t)

	rec, _ := f.call(t, f.token[:len(f.token)-1])
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestSession_Expirada401(t *testing.T) {
	f := newSessionFixture(t)

	f.clock.advance(169 * time.Hour)
	rec, actor := f.call(t, f.token)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Nil(t, actor)
	assertCookieCleared(t, rec)
	assert.Equal(t, 0, f.sessions.Count(), "sessao expirada e apagada do banco")
}

// O teto absoluto nunca e renovado: e o que garante que uma sessao roubada nao
// vive para sempre so por ser usada.
func TestSession_TetoAbsolutoNaoDesliza(t *testing.T) {
	f := newSessionFixture(t)

	// Usa a sessao a cada 6 dias, dentro do TTL deslizante de 7 — o expires_at
	// desliza a cada uso e a sessao nunca expira por inatividade.
	for i := range 4 {
		f.clock.advance(6 * 24 * time.Hour)
		rec, _ := f.call(t, f.token)
		require.Equal(t, http.StatusOK, rec.Code, "uso no dia %d", (i+1)*6)
	}

	// Dia 30: o absolute_expires_at de 720h, que nunca foi renovado.
	f.clock.advance(6 * 24 * time.Hour)
	rec, _ := f.call(t, f.token)
	assert.Equal(t, http.StatusUnauthorized, rec.Code,
		"passado o absolute_expires_at, uso continuo nao salva a sessao")
}

func TestSession_UsuarioInativo401(t *testing.T) {
	tests := map[string]func(*entity.User){
		"desativado": func(u *entity.User) { u.Status = entity.UserStatusDisabled },
		"apagado":    func(u *entity.User) { now := time.Now(); u.DeletedAt = &now },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			f := newSessionFixture(t)
			u, ok := f.users.Get(f.userID)
			require.True(t, ok)
			mutate(&u)
			f.users.Put(u)

			rec, actor := f.call(t, f.token)
			assert.Equal(t, http.StatusUnauthorized, rec.Code)
			assert.Nil(t, actor)
		})
	}
}

// O expires_at desliza a cada uso, mas o UPDATE so vai ao banco depois de 5 min:
// senao toda requisicao autenticada viraria uma escrita.
func TestSession_DeslizamentoTemFolgaDe5Minutos(t *testing.T) {
	f := newSessionFixture(t)

	f.clock.advance(time.Minute)
	rec, _ := f.call(t, f.token)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 0, f.sessions.SlideHits, "1 min nao grava")

	f.clock.advance(4 * time.Minute)
	rec, _ = f.call(t, f.token)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 0, f.sessions.SlideHits, "5 min exatos ainda nao gravam")

	f.clock.advance(2 * time.Minute)
	rec, _ = f.call(t, f.token)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, f.sessions.SlideHits, "passados 5 min, grava")

	// O cookie e reemitido junto: sem isso o Max-Age original mataria o cookie no
	// cliente enquanto a sessao segue viva no banco.
	cookie := findCookie(rec, middleware.SessionCookieName)
	require.NotNil(t, cookie, "o deslizamento tem que reemitir o cookie")
	assert.Equal(t, f.token, cookie.Value, "mesmo token, so o prazo muda")
	assert.Positive(t, cookie.MaxAge)
}

func TestSetSessionCookie_Atributos(t *testing.T) {
	rec := httptest.NewRecorder()
	now := time.Now()
	middleware.SetSessionCookie(rec, "tok", now.Add(168*time.Hour), false, now)

	cookie := findCookie(rec, middleware.SessionCookieName)
	require.NotNil(t, cookie)

	assert.Equal(t, "tok", cookie.Value)
	assert.Equal(t, "/", cookie.Path)
	// HttpOnly: um XSS nao consegue ler o cookie e roubar a sessao.
	assert.True(t, cookie.HttpOnly)
	// SameSite=Strict remove a classe de CSRF sem precisar de token.
	assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
	assert.False(t, cookie.Secure, "COOKIE_SECURE=false em dev, sobre http")
	assert.InDelta(t, (168 * time.Hour).Seconds(), float64(cookie.MaxAge), 5)
}

func TestSetSessionCookie_SecureQuandoConfigurado(t *testing.T) {
	rec := httptest.NewRecorder()
	now := time.Now()
	middleware.SetSessionCookie(rec, "tok", now.Add(time.Hour), true, now)

	cookie := findCookie(rec, middleware.SessionCookieName)
	require.NotNil(t, cookie)
	assert.True(t, cookie.Secure)
}

func TestClearSessionCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	middleware.ClearSessionCookie(rec, false)
	assertCookieCleared(t, rec)
}

func findCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() { //nolint:bodyclose // ResponseRecorder nao abre corpo
		if c.Name == name {
			return c
		}
	}
	return nil
}

func assertCookieCleared(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	cookie := findCookie(rec, middleware.SessionCookieName)
	require.NotNil(t, cookie, "o cookie morto tem que ser apagado no cliente")
	assert.Empty(t, cookie.Value)
	assert.Negative(t, cookie.MaxAge)
}
