package handler

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/handler/dto"
	"planograma/backend/internal/middleware"
	"planograma/backend/internal/platform"
	"planograma/backend/internal/service"
)

// AuthHandler expoe registro, login, logout, /me e troca de senha.
type AuthHandler struct {
	auth *service.AuthService
	// credLimiter aplica RATE_LIMIT_AUTH por credencial. O limite por IP ja vem
	// do middleware; o limite por e-mail e o que trava password spraying, onde o
	// atacante troca de conta a cada tentativa e nunca estoura o limite por IP de
	// uma conta so.
	credLimiter  *middleware.Limiter
	cookieSecure bool
	now          func() time.Time
}

func NewAuthHandler(
	auth *service.AuthService,
	credLimiter *middleware.Limiter,
	cookieSecure bool,
	now func() time.Time,
) *AuthHandler {
	if now == nil {
		now = time.Now
	}
	return &AuthHandler{auth: auth, credLimiter: credLimiter, cookieSecure: cookieSecure, now: now}
}

// Register cria a conta e ja abre sessao: quem acabou de se registrar entra
// direto, sem passar pela tela de login.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterRequest
	if err := platform.DecodeJSON(r, &req); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	if !h.allowCredential(w, r, req.Email) {
		return
	}

	user, err := h.auth.Register(r.Context(), service.RegisterInput{
		Name:     req.Name,
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}

	if err := h.openSession(w, r, user.ID); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusCreated, dto.UserFromEntity(user))
}

// Login confere as credenciais e abre sessao.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if err := platform.DecodeJSON(r, &req); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	if !h.allowCredential(w, r, req.Email) {
		return
	}

	user, err := h.auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}

	if err := h.openSession(w, r, user.ID); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, dto.UserFromEntity(user))
}

// Logout apaga a sessao no banco e o cookie no cliente.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(middleware.SessionCookieName)
	if err == nil && cookie.Value != "" {
		if err := h.auth.Logout(r.Context(), cookie.Value); err != nil {
			platform.WriteError(w, r, err)
			return
		}
	}
	middleware.ClearSessionCookie(w, h.cookieSecure)
	// Suspende o bypass de DEV_AUTO_LOGIN por um tempo. No build sem `-tags dev` esta
	// chamada e um no-op que o compilador remove: sem isso, o bypass recriaria a
	// sessao na proxima requisicao e a tela de login nunca apareceria.
	middleware.DevOptOutOnLogout(w, h.cookieSecure)

	platform.WriteJSON(w, r, http.StatusNoContent, nil)
}

// Me devolve o usuario da sessao. Monta a resposta a partir do ator que o
// middleware ja carregou — sem uma segunda ida ao banco.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	actor, ok := authz.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, derr.Unauthenticated("sessao ausente ou expirada"))
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, dto.UserFromActor(actor))
}

// ChangePassword troca a senha e derruba as outras sessoes do usuario.
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	actor, ok := authz.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, derr.Unauthenticated("sessao ausente ou expirada"))
		return
	}

	var req dto.ChangePasswordRequest
	if err := platform.DecodeJSON(r, &req); err != nil {
		platform.WriteError(w, r, err)
		return
	}

	// Argon2 custa ~100 ms e 64 MiB por chamada, e esta rota faz duas. Sem limite
	// por usuario, um laco aqui derruba o processo por memoria muito antes de o
	// limite global de 600/min reclamar.
	if !h.allowKey(w, r, "user:"+actor.UserID.String()) {
		return
	}

	sessionID, err := uuid.Parse(platform.SessionID(r.Context()))
	if err != nil {
		platform.WriteError(w, r, derr.Internal("id de sessao ausente no contexto", err))
		return
	}

	if err := h.auth.ChangePassword(
		r.Context(), actor.UserID, sessionID, req.CurrentPassword, req.NewPassword,
	); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusNoContent, nil)
}

// openSession cria a sessao e grava o cookie.
func (h *AuthHandler) openSession(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	grant, err := h.auth.StartSession(
		r.Context(),
		userID,
		platform.ClientIP(r.Context()),
		r.UserAgent(),
	)
	if err != nil {
		return err
	}
	middleware.SetSessionCookie(w, grant.Token, grant.ExpiresAt, h.cookieSecure, h.now())
	return nil
}

// allowCredential aplica o limite por e-mail normalizado. E-mail vazio cai no
// limite por IP, que o middleware ja aplicou.
func (h *AuthHandler) allowCredential(w http.ResponseWriter, r *http.Request, rawEmail string) bool {
	email := service.NormalizeEmail(rawEmail)
	if email == "" {
		return true
	}
	return h.allowKey(w, r, "email:"+email)
}

func (h *AuthHandler) allowKey(w http.ResponseWriter, r *http.Request, key string) bool {
	if h.credLimiter == nil {
		return true
	}
	d := h.credLimiter.Allow("auth:" + key)
	middleware.WriteRateLimitHeaders(w, d)
	if !d.Allowed {
		platform.WriteError(w, r, middleware.TooManyRequests(d))
		return false
	}
	return true
}
