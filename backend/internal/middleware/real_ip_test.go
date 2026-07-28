package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/middleware"
	"planograma/backend/internal/platform"
)

func resolvedIP(t *testing.T, remoteAddr, xff string, trusted []netip.Prefix) string {
	t.Helper()

	var got string
	h := middleware.RealIP(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = platform.ClientIP(r.Context())
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil)
	req.RemoteAddr = remoteAddr
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	h.ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func mustPrefixes(t *testing.T, cidrs ...string) []netip.Prefix {
	t.Helper()
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, c := range cidrs {
		p, err := netip.ParsePrefix(c)
		require.NoError(t, err)
		out = append(out, p)
	}
	return out
}

// Sem TRUSTED_PROXIES configurado (o caso de dev), o X-Forwarded-For e ignorado.
// Confiar nele aqui deixaria qualquer cliente escolher o proprio IP e o rate
// limit por IP deixaria de existir.
func TestRealIP_IgnoraXFFSemProxyConfiado(t *testing.T) {
	got := resolvedIP(t, "203.0.113.9:1234", "1.2.3.4", nil)
	assert.Equal(t, "203.0.113.9", got)
}

func TestRealIP_IgnoraXFFDePeerNaoConfiado(t *testing.T) {
	trusted := mustPrefixes(t, "10.0.0.0/8")
	got := resolvedIP(t, "203.0.113.9:1234", "1.2.3.4", trusted)
	assert.Equal(t, "203.0.113.9", got, "o peer nao esta na faixa confiada")
}

func TestRealIP_UsaXFFDePeerConfiado(t *testing.T) {
	trusted := mustPrefixes(t, "10.0.0.0/8")
	got := resolvedIP(t, "10.0.0.5:1234", "198.51.100.23", trusted)
	assert.Equal(t, "198.51.100.23", got)
}

// Com varios saltos, andamos da direita para a esquerda e paramos no primeiro que
// nao e proxy nosso: e o ultimo salto que o cliente nao consegue falsificar.
func TestRealIP_ParaNoPrimeiroSaltoNaoConfiado(t *testing.T) {
	trusted := mustPrefixes(t, "10.0.0.0/8")

	got := resolvedIP(t, "10.0.0.1:1234", "1.1.1.1, 198.51.100.23, 10.0.0.9", trusted)
	assert.Equal(t, "198.51.100.23", got,
		"10.0.0.9 e nosso proxy; 198.51.100.23 e o ultimo salto real")
}

// Um cliente injetando XFF falso na frente da cadeia nao consegue se passar por
// outro IP: o valor usado e o da direita, escrito pelo nosso proxy.
func TestRealIP_ClienteNaoFalsificaComXFFInjetado(t *testing.T) {
	trusted := mustPrefixes(t, "10.0.0.0/8")

	got := resolvedIP(t, "10.0.0.1:1234", "9.9.9.9, 203.0.113.50", trusted)
	assert.Equal(t, "203.0.113.50", got)
}

func TestRealIP_XFFComLixo(t *testing.T) {
	trusted := mustPrefixes(t, "10.0.0.0/8")

	tests := map[string]string{
		"vazio":             "",
		"nao e ip":          "nao-e-ip",
		"lixo e ip valido":  "nao-e-ip, 198.51.100.7",
		"virgulas sozinhas": ",,,",
		"espacos":           "   198.51.100.8   ",
	}

	for name, xff := range tests {
		t.Run(name, func(t *testing.T) {
			got := resolvedIP(t, "10.0.0.1:1234", xff, trusted)
			assert.NotEmpty(t, got, "sempre resolve algum IP, nunca string vazia")
		})
	}

	assert.Equal(t, "198.51.100.7", resolvedIP(t, "10.0.0.1:1234", "nao-e-ip, 198.51.100.7", trusted))
	assert.Equal(t, "10.0.0.1", resolvedIP(t, "10.0.0.1:1234", "nao-e-ip", trusted),
		"sem nenhum salto utilizavel, cai no IP do socket")
}

func TestRealIP_IPv6(t *testing.T) {
	trusted := mustPrefixes(t, "::1/128")
	got := resolvedIP(t, "[::1]:1234", "2001:db8::1", trusted)
	assert.Equal(t, "2001:db8::1", got)
}

// Um IP solto em TRUSTED_PROXIES (sem /32) tambem vale.
func TestRealIP_AceitaIPSoltoComoPrefixo(t *testing.T) {
	cfg, err := platform.LoadConfig(func(key string) string {
		switch key {
		case "TRUSTED_PROXIES":
			return "10.0.0.1, 192.168.0.0/16"
		case "SESSION_SECRET", "PASSWORD_PEPPER":
			return "0123456789012345678901234567890123456789"
		default:
			return ""
		}
	})
	require.NoError(t, err)
	require.Len(t, cfg.TrustedProxies, 2)

	assert.Equal(t, "198.51.100.4",
		resolvedIP(t, "10.0.0.1:99", "198.51.100.4", cfg.TrustedProxies))
	assert.Equal(t, "198.51.100.5",
		resolvedIP(t, "192.168.7.7:99", "198.51.100.5", cfg.TrustedProxies))
	assert.Equal(t, "203.0.113.1",
		resolvedIP(t, "203.0.113.1:99", "198.51.100.6", cfg.TrustedProxies))
}

func TestConfig_TrustedProxiesInvalidoFalhaNoBoot(t *testing.T) {
	_, err := platform.LoadConfig(func(key string) string {
		switch key {
		case "TRUSTED_PROXIES":
			return "nao-e-cidr"
		case "SESSION_SECRET", "PASSWORD_PEPPER":
			return "0123456789012345678901234567890123456789"
		default:
			return ""
		}
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "TRUSTED_PROXIES")
}
