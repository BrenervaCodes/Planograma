package middleware

import (
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"planograma/backend/internal/platform"
)

// Logger injeta no contexto um logger com o request_id e registra uma linha por
// requisicao concluida.
//
// O campo `route` e o padrao registrado no chi (`/api/stores/{id}`), nao a URL
// com o id concreto — a URL crua transforma cada requisicao em uma serie de log
// distinta e inutil para agregacao.
//
// Erro de cliente (4xx) sai como `warn`. Reservar `error` para 5xx e o que
// mantem o alerta de erro significando "o servidor quebrou".
func Logger(base zerolog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestID := platform.RequestID(r.Context())
			reqLog := base.With().Str("request_id", requestID).Logger()

			ctx := reqLog.WithContext(r.Context())
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

			start := time.Now()
			next.ServeHTTP(rec, r.WithContext(ctx))
			elapsed := time.Since(start)

			event := reqLog.WithLevel(levelFor(rec.status)).
				Str("method", r.Method).
				Str("route", routePattern(r)).
				Int("status", rec.status).
				Int64("bytes", rec.written).
				Dur("duration_ms", elapsed).
				Str("ip", clientIP(r))

			if userID := platform.UserID(r.Context()); userID != "" {
				event = event.Str("user_id", userID)
			}
			event.Msg("request")
		})
	}
}

func levelFor(status int) zerolog.Level {
	switch {
	case status >= http.StatusInternalServerError:
		return zerolog.ErrorLevel
	case status >= http.StatusBadRequest:
		return zerolog.WarnLevel
	default:
		return zerolog.InfoLevel
	}
}

// routePattern devolve o padrao de rota do chi. Cai para a URL apenas quando
// nenhuma rota casou (404), onde nao existe padrao.
func routePattern(r *http.Request) string {
	if rctx := chi.RouteContext(r.Context()); rctx != nil {
		if pattern := rctx.RoutePattern(); pattern != "" {
			return pattern
		}
	}
	return "unmatched"
}

// clientIP usa o IP do socket. X-Forwarded-For so entra na F2, condicionado a
// TRUSTED_PROXIES — confiar no header sem isso deixa qualquer cliente escolher
// o proprio IP e furar o rate limit.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// statusRecorder guarda status e bytes escritos para a linha de log.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	written     int64
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(status int) {
	if s.wroteHeader {
		return
	}
	s.status = status
	s.wroteHeader = true
	s.ResponseWriter.WriteHeader(status)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if !s.wroteHeader {
		s.WriteHeader(http.StatusOK)
	}
	n, err := s.ResponseWriter.Write(b)
	s.written += int64(n)
	// Repassa o erro do writer original sem envolver: quem chama Write espera a
	// semantica de io.Writer.
	return n, err
}

// Unwrap expoe o writer original para http.NewResponseController (Flush,
// Hijack, deadlines).
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }
