//go:build dev

package middleware

import (
	"context"
	"net/http"
	"time"

	"github.com/rs/zerolog"
)

// DevAutoLoginCompiled diz se o bypass existe neste binario. `true` porque este
// arquivo so entra com `-tags dev`.
const DevAutoLoginCompiled = true

// DevAutoLogin autentica sem credencial, assumindo o usuario de DEV_AUTO_LOGIN.
//
// **Isto desliga a autenticacao.** Existe atras de quatro travas:
//
//  1. build tag: o codigo nao esta no binario sem `-tags dev` (ver devauth_off.go);
//  2. a config recusa subir com ENV=production, ou com bind fora de loopback;
//  3. WARN em toda inicializacao e header `X-Dev-Auto-Login` na resposta em que
//     dispara;
//  4. um teste no build default garante 401 mesmo com a variavel preenchida.
//
// Comportamento: dispara **apenas** quando nao ha sessao valida. Ao disparar, cria
// uma sessao **real** (linha em `sessions` + Set-Cookie) e injeta o cookie na
// propria requisicao, para o middleware de sessao seguir o mesmo caminho de
// producao — o bypass nao escreve ator no contexto, senao o caminho exercitado em
// dev seria diferente do que roda de verdade.
func DevAutoLogin(starter DevSessionStarter, opts DevAutoLoginOptions) func(http.Handler) http.Handler {
	now := opts.Now
	if now == nil {
		now = time.Now
	}

	return func(next http.Handler) http.Handler {
		if opts.Email == "" {
			return next
		}

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			log := zerolog.Ctx(ctx)

			if !shouldAutoLogin(ctx, r, starter) {
				next.ServeHTTP(w, r)
				return
			}

			userID, err := starter.UserIDByEmail(ctx, opts.Email)
			if err != nil {
				// Nao criamos usuario em silencio. A config valida o e-mail no boot;
				// chegar aqui significa que ele foi apagado com o processo no ar.
				log.Error().Err(err).Str("email", opts.Email).
					Msg("DEV_AUTO_LOGIN: usuario nao encontrado; rode `make db-seed`")
				next.ServeHTTP(w, r)
				return
			}

			token, expiresAt, err := starter.StartSession(ctx, userID, clientIP(r), r.UserAgent())
			if err != nil {
				log.Error().Err(err).Msg("DEV_AUTO_LOGIN: falha ao abrir sessao")
				next.ServeHTTP(w, r)
				return
			}

			SetSessionCookie(w, token, expiresAt, opts.CookieSecure, now())
			// Trava 3: a resposta em que o bypass disparou fica marcada. Nao vai em
			// toda resposta de proposito — um login real nao carrega o header, e e
			// isso que o criterio de aceite verifica.
			w.Header().Set(HeaderDevAutoLogin, opts.Email)

			log.Warn().Str("email", opts.Email).Str("route", routePattern(r)).
				Msg("DEV_AUTO_LOGIN: sessao criada sem credencial")

			// O cookie entra na **requisicao** para o middleware de sessao adiante
			// fazer a busca de verdade. E o que garante que o caminho e o mesmo de
			// producao.
			replaceRequestSessionCookie(r, token)
			next.ServeHTTP(w, r)
		})
	}
}

// shouldAutoLogin decide se o bypass entra em acao.
func shouldAutoLogin(ctx context.Context, r *http.Request, starter DevSessionStarter) bool {
	// O logout suspende o bypass por um tempo. Sem isso ele recriaria a sessao na
	// hora e a tela de login nunca apareceria.
	if c, err := r.Cookie(DevOptOutCookie); err == nil && c.Value != "" {
		return false
	}

	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		return true
	}
	// Sessao real sempre vence. Mas cookie **invalido** (expirado, ou de um banco
	// recriado) nao pode travar o dev em 401 para sempre — nesse caso o bypass
	// assume e substitui.
	return !starter.SessionValid(ctx, c.Value)
}

// replaceRequestSessionCookie troca o cookie de sessao **da requisicao**.
//
// Nao da para simplesmente `r.AddCookie`: ele concatena no header, e `r.Cookie`
// devolve a **primeira** ocorrencia. Com um cookie velho presente, o valor invalido
// venceria o token novo e o middleware de sessao responderia 401 — o bypass pareceria
// nao funcionar depois de a sessao de dev expirar.
func replaceRequestSessionCookie(r *http.Request, token string) {
	existing := r.Cookies()
	r.Header.Del("Cookie")

	for _, c := range existing {
		if c.Name == SessionCookieName {
			continue
		}
		r.AddCookie(c)
	}
	// gosec G124 marca todo literal de http.Cookie, mas este e um cookie de
	// **requisicao**: Secure, HttpOnly e SameSite sao atributos de resposta e nao
	// existem aqui. O cookie que vai para o cliente e gravado por SetSessionCookie,
	// com todos eles.
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token}) //nolint:gosec // cookie de requisicao
}

// DevOptOutOnLogout suspende o bypass depois de um logout, para a tela de login
// conseguir aparecer.
func DevOptOutOnLogout(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure vem de COOKIE_SECURE, como o cookie de sessao
		Name:     DevOptOutCookie,
		Value:    "1",
		Path:     "/",
		MaxAge:   int(devOptOutTTL.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}
