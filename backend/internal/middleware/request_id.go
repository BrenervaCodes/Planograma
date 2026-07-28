package middleware

import (
	"net/http"

	"github.com/google/uuid"

	"planograma/backend/internal/platform"
)

// HeaderRequestID e o header de correlacao, aceito na entrada e ecoado sempre.
const HeaderRequestID = "X-Request-ID"

// maxRequestIDLen limita o id vindo do cliente. Sem limite, um header de 1 MB
// entraria em toda linha de log.
const maxRequestIDLen = 64

// RequestID reaproveita o X-Request-ID do cliente quando ele e utilizavel, e
// gera um UUID caso contrario. O valor volta sempre no header da resposta.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := sanitizeRequestID(r.Header.Get(HeaderRequestID))
		if id == "" {
			id = uuid.NewString()
		}

		w.Header().Set(HeaderRequestID, id)
		next.ServeHTTP(w, r.WithContext(platform.WithRequestID(r.Context(), id)))
	})
}

// sanitizeRequestID aceita apenas [A-Za-z0-9._-] e devolve "" para qualquer
// outra coisa. Nao sanitizar deixa o cliente injetar CRLF no header ecoado e
// quebras de linha nos logs.
func sanitizeRequestID(raw string) string {
	if raw == "" || len(raw) > maxRequestIDLen {
		return ""
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c >= 'a' && c <= 'z',
			c >= 'A' && c <= 'Z',
			c >= '0' && c <= '9',
			c == '-', c == '_', c == '.':
		default:
			return ""
		}
	}
	return raw
}
