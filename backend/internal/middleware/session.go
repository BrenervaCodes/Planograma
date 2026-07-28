package middleware

import (
	"errors"
	"net/http"
	"time"

	"github.com/rs/zerolog"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/repository"
	"planograma/backend/internal/platform"
)

// SessionCookieName e o nome do unico cookie da aplicacao.
const SessionCookieName = "session"

// SessionOptions sao os parametros de cookie e TTL, vindos da config.
type SessionOptions struct {
	TTL          time.Duration
	CookieSecure bool
	// Now e injetavel para os testes controlarem a expiracao.
	Now func() time.Time
}

// Session autentica a requisicao pelo cookie de sessao.
//
// Uma unica query com join traz sessao e usuario. Depois valida, em ordem:
// expires_at, absolute_expires_at, users.status e users.deleted_at. Qualquer
// falha responde 401 — nunca 403, que ja significaria "voce esta autenticado mas
// nao pode".
func Session(
	sessions repository.SessionRepository,
	userStores repository.UserStoreRepository,
	opts SessionOptions,
) func(http.Handler) http.Handler {
	now := opts.Now
	if now == nil {
		now = time.Now
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(SessionCookieName)
			if err != nil || cookie.Value == "" {
				platform.WriteError(w, r, errNoSession())
				return
			}

			ctx := r.Context()
			log := zerolog.Ctx(ctx)
			tokenHash := crypto.HashToken(cookie.Value)

			session, user, err := sessions.FindByTokenHashWithUser(ctx, tokenHash)
			if err != nil {
				if errors.Is(err, derr.ErrNotFound) {
					ClearSessionCookie(w, opts.CookieSecure)
					platform.WriteError(w, r, errNoSession())
					return
				}
				platform.WriteError(w, r, err)
				return
			}

			at := now()
			if !session.IsValidAt(at) || !user.CanAuthenticate() {
				// Sessao expirada nao precisa ficar no banco ocupando espaco.
				if !session.IsValidAt(at) {
					if err := sessions.DeleteByID(ctx, session.ID); err != nil {
						log.Warn().Err(err).Msg("falha ao apagar sessao expirada")
					}
				}
				ClearSessionCookie(w, opts.CookieSecure)
				platform.WriteError(w, r, errNoSession())
				return
			}

			// Deslizamento do expires_at, gravado no maximo a cada 5 min por
			// sessao. O cookie e reemitido junto: sem isso o Max-Age original
			// mataria o cookie no cliente enquanto a sessao segue viva no banco,
			// e o deslizamento nao teria efeito nenhum.
			if session.NeedsSlidingWrite(at) {
				nextExpiry := session.SlideTo(at, opts.TTL)
				if err := sessions.Slide(ctx, session.ID, nextExpiry, at); err != nil {
					log.Warn().Err(err).Msg("falha ao renovar expires_at da sessao")
				} else {
					SetSessionCookie(w, cookie.Value, nextExpiry, opts.CookieSecure, at)
				}
			}

			actor := user.Actor()

			// StoreIDs so e carregado quando faz diferenca. Para quem tem escopo
			// total — o caso comum — essa query nao acontece.
			if !actor.ScopeAllStores && actor.Role != authz.RoleAdmin {
				storeIDs, err := userStores.StoreIDsFor(ctx, actor.UserID)
				if err != nil {
					// Nao da para seguir sem saber o escopo: continuar com a lista
					// vazia mostraria "nenhuma loja" como se fosse a verdade, e
					// continuar sem filtro mostraria todas. As duas mentem.
					platform.WriteError(w, r, err)
					return
				}
				actor.StoreIDs = storeIDs
			}

			ctx = authz.WithActor(ctx, actor)
			ctx = platform.WithUserID(ctx, actor.UserID.String())
			ctx = platform.WithSessionID(ctx, session.ID.String())

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// errNoSession e a mesma resposta para cookie ausente, sessao inexistente,
// expirada ou usuario desativado. Diferenciar entregaria informacao de graca.
func errNoSession() error {
	return derr.Unauthenticated("sessao ausente ou expirada")
}

// SetSessionCookie grava o cookie de sessao.
//
// HttpOnly: JavaScript nao le, entao um XSS nao rouba a sessao.
// SameSite=Strict: o cookie nao acompanha requisicao vinda de outro site, o que
// remove a classe de CSRF sem precisar de token.
func SetSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time, secure bool, now time.Time) {
	maxAge := int(expiresAt.Sub(now).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	// gosec G124 nao consegue provar que Secure e true porque vem da config. Em
	// dev sobre http ele e false de proposito; em producao a config *recusa subir*
	// com COOKIE_SECURE=false, que e onde a garantia mora.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure vem de COOKIE_SECURE; ver acima
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}

// ClearSessionCookie apaga o cookie no cliente. Chamado no logout e sempre que a
// sessao apresentada nao vale mais — assim o navegador para de reenviar um token
// morto em toda requisicao.
func ClearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // mesmo caso do SetSessionCookie, e aqui o valor e vazio
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}
