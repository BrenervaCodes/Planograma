package middleware

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"planograma/backend/internal/platform"
)

// RealIP resolve o IP do cliente uma vez por requisicao e guarda no contexto,
// para logger e rate limit usarem o mesmo valor.
//
// X-Forwarded-For so e considerado quando o peer da conexao esta em
// TRUSTED_PROXIES. Confiar no header sem essa condicao deixa qualquer cliente
// escolher o proprio IP — e o rate limit por IP deixa de existir.
func RealIP(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := resolveClientIP(r, trusted)
			next.ServeHTTP(w, r.WithContext(platform.WithClientIP(r.Context(), ip)))
		})
	}
}

func resolveClientIP(r *http.Request, trusted []netip.Prefix) string {
	peer := socketIP(r)
	if len(trusted) == 0 || !inPrefixes(peer, trusted) {
		return peer
	}

	chain := r.Header.Get("X-Forwarded-For")
	if chain == "" {
		return peer
	}

	// A cadeia e "cliente, proxy1, proxy2...". Andamos da direita para a esquerda
	// e paramos no primeiro endereco que nao e um proxy nosso: e o ultimo salto
	// que o cliente nao consegue falsificar.
	parts := strings.Split(chain, ",")
	if len(parts) > maxForwardedHops {
		parts = parts[len(parts)-maxForwardedHops:]
	}
	for i := len(parts) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
		if err != nil {
			continue
		}
		if candidate := addr.Unmap().String(); !inPrefixes(candidate, trusted) {
			return candidate
		}
	}
	return peer
}

// maxForwardedHops limita quantos saltos do XFF olhamos. Um header gigante nao
// deve virar trabalho proporcional no caminho de toda requisicao.
const maxForwardedHops = 50

func socketIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func inPrefixes(ip string, prefixes []netip.Prefix) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, p := range prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}
