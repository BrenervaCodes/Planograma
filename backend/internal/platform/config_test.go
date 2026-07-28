package platform_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/platform"
)

// validEnv e um ambiente minimo que carrega sem erro. Cada teste altera so o
// que quer exercitar.
func validEnv() map[string]string {
	return map[string]string{
		"ENV":             "development",
		"SESSION_SECRET":  strings.Repeat("a", 64),
		"PASSWORD_PEPPER": strings.Repeat("b", 64),
	}
}

func getenvFrom(env map[string]string) platform.Getenv {
	return func(key string) string { return env[key] }
}

func TestLoadConfig_DefaultsDeDesenvolvimento(t *testing.T) {
	cfg, err := platform.LoadConfig(getenvFrom(validEnv()))
	require.NoError(t, err)

	assert.Equal(t, "development", cfg.Env)
	assert.Equal(t, "127.0.0.1:8080", cfg.Addr())
	assert.False(t, cfg.IsProduction())
	assert.Equal(t, 168*time.Hour, cfg.SessionTTL)
	assert.Equal(t, 720*time.Hour, cfg.SessionAbsoluteTTL)
	assert.Equal(t, int64(1<<20), cfg.MaxJSONBodyBytes)
	assert.Equal(t, int64(5<<20), cfg.MaxUploadBytes)
	assert.True(t, cfg.AllowOpenRegistration)
	assert.Equal(t, platform.RateLimit{Count: 20, Window: 15 * time.Minute}, cfg.RateLimitAuth)
	assert.Equal(t, platform.RateLimit{Count: 600, Window: time.Minute}, cfg.RateLimitGlobal)
	assert.Equal(t, 25, cfg.DB.MaxOpenConns)
}

// A regra da F1: acumular *todos* os erros. Falhar no primeiro obriga a subir o
// processo uma vez por variavel errada.
func TestLoadConfig_AcumulaTodosOsErros(t *testing.T) {
	env := map[string]string{
		"HTTP_PORT":            "nao-e-numero",
		"LOG_FORMAT":           "xml",
		"DB_CONN_MAX_LIFETIME": "trinta-minutos",
		"RATE_LIMIT_AUTH":      "20 por 15m",
		"COOKIE_SECURE":        "talvez",
		// SESSION_SECRET e PASSWORD_PEPPER ausentes de proposito.
	}

	_, err := platform.LoadConfig(getenvFrom(env))
	require.Error(t, err)

	ce, ok := platform.AsConfigError(err)
	require.True(t, ok, "deveria ser *platform.ConfigError")

	joined := strings.Join(ce.Problems, "\n")
	for _, key := range []string{
		"HTTP_PORT", "LOG_FORMAT", "DB_CONN_MAX_LIFETIME",
		"RATE_LIMIT_AUTH", "COOKIE_SECURE", "SESSION_SECRET", "PASSWORD_PEPPER",
	} {
		assert.Contains(t, joined, key, "o relatorio deve citar %s", key)
	}
	assert.GreaterOrEqual(t, len(ce.Problems), 7)
	assert.Contains(t, err.Error(), "problema(s)")
}

func TestLoadConfig_Segredos(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"ausente", "", "obrigatorio"},
		{"placeholder do .env.example", "CHANGE_ME_32_BYTES_HEX_mais_padding_aqui", "CHANGE_ME"},
		{"placeholder minusculo", strings.Repeat("x", 24) + "change_me", "CHANGE_ME"},
		{"curto demais", strings.Repeat("a", 31), "minimo 32"},
		{"exatamente 32 bytes", strings.Repeat("a", 32), ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := validEnv()
			env["SESSION_SECRET"] = tt.value

			_, err := platform.LoadConfig(getenvFrom(env))

			if tt.want == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			ce, ok := platform.AsConfigError(err)
			require.True(t, ok)
			assert.Contains(t, strings.Join(ce.Problems, "\n"), tt.want)
		})
	}
}

func TestLoadConfig_ProducaoExigeTravas(t *testing.T) {
	env := validEnv()
	env["ENV"] = "production"
	env["COOKIE_SECURE"] = "false"
	env["DB_SSL_MODE"] = "disable"
	env["LOG_FORMAT"] = "console"
	env["DEV_AUTO_LOGIN"] = "dev@planograma.local"

	_, err := platform.LoadConfig(getenvFrom(env))
	require.Error(t, err)

	ce, ok := platform.AsConfigError(err)
	require.True(t, ok)

	joined := strings.Join(ce.Problems, "\n")
	assert.Contains(t, joined, "COOKIE_SECURE=true")
	assert.Contains(t, joined, "DB_SSL_MODE")
	assert.Contains(t, joined, "LOG_FORMAT=json")
	assert.Contains(t, joined, "DEV_AUTO_LOGIN vazio")
}

func TestLoadConfig_ProducaoBemConfigurada(t *testing.T) {
	env := validEnv()
	env["ENV"] = "production"
	env["COOKIE_SECURE"] = "true"
	env["DB_SSL_MODE"] = "require"
	env["LOG_FORMAT"] = "json"
	env["DEV_AUTO_LOGIN"] = ""
	env["PUBLIC_BASE_URL"] = "https://planograma.example.com"

	cfg, err := platform.LoadConfig(getenvFrom(env))
	require.NoError(t, err)
	assert.True(t, cfg.IsProduction())
	assert.True(t, cfg.CookieSecure)
	assert.Equal(t, "https://planograma.example.com", cfg.PublicBaseURL)
}

// PUBLIC_BASE_URL vira o `file_url` do upload, entao em producao ela nao pode ser
// http: o navegador bloquearia a imagem numa pagina https, e a URL vazaria por
// texto claro.
func TestLoadConfig_ProducaoExigeBaseURLEmHTTPS(t *testing.T) {
	env := validEnv()
	env["ENV"] = "production"
	env["COOKIE_SECURE"] = "true"
	env["DB_SSL_MODE"] = "require"
	env["LOG_FORMAT"] = "json"
	env["PUBLIC_BASE_URL"] = "http://planograma.example.com"

	_, err := platform.LoadConfig(getenvFrom(env))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "PUBLIC_BASE_URL em https")
}

// Sem PUBLIC_BASE_URL, o default vem do bind — mas loopback e wildcard viram
// `localhost`.
//
// Nao e cosmetica: o cookie de sessao e escopado por host. Um `file_url` em
// 127.0.0.1 enquanto a pagina esta em localhost e outra origem para o navegador, o
// cookie nao acompanha o <img src>, e a imagem volta 401. Verificado por curl.
func TestLoadConfig_PublicBaseURLDefault(t *testing.T) {
	tests := map[string]string{
		"127.0.0.1": "http://localhost:8080",
		"0.0.0.0":   "http://localhost:8080",
		"::1":       "http://localhost:8080",
		"localhost": "http://localhost:8080",
		"api.local": "http://api.local:8080",
	}

	for host, want := range tests {
		t.Run(host, func(t *testing.T) {
			env := validEnv()
			env["HTTP_HOST"] = host
			env["HTTP_PORT"] = "8080"

			cfg, err := platform.LoadConfig(getenvFrom(env))
			require.NoError(t, err)
			assert.Equal(t, want, cfg.PublicBaseURL)
		})
	}
}

func TestLoadConfig_PublicBaseURLSemEsquema(t *testing.T) {
	env := validEnv()
	env["PUBLIC_BASE_URL"] = "planograma.example.com"

	_, err := platform.LoadConfig(getenvFrom(env))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "PUBLIC_BASE_URL")
}

// A barra final e removida, para o file_url nao sair com barra dupla.
func TestLoadConfig_PublicBaseURLSemBarraFinal(t *testing.T) {
	env := validEnv()
	env["PUBLIC_BASE_URL"] = "https://planograma.example.com/"

	cfg, err := platform.LoadConfig(getenvFrom(env))
	require.NoError(t, err)
	assert.Equal(t, "https://planograma.example.com", cfg.PublicBaseURL)
}

func TestLoadConfig_RateLimit(t *testing.T) {
	tests := []struct {
		raw     string
		want    platform.RateLimit
		wantErr bool
	}{
		{raw: "20/15m", want: platform.RateLimit{Count: 20, Window: 15 * time.Minute}},
		{raw: "600/1m", want: platform.RateLimit{Count: 600, Window: time.Minute}},
		{raw: "1/1s", want: platform.RateLimit{Count: 1, Window: time.Second}},
		{raw: "20", wantErr: true},
		{raw: "0/15m", wantErr: true},
		{raw: "-5/15m", wantErr: true},
		{raw: "20/quinze", wantErr: true},
		{raw: "20/0s", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			env := validEnv()
			env["RATE_LIMIT_AUTH"] = tt.raw

			cfg, err := platform.LoadConfig(getenvFrom(env))
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, cfg.RateLimitAuth)
		})
	}
}

func TestLoadConfig_TTLIncoerente(t *testing.T) {
	env := validEnv()
	env["SESSION_TTL"] = "800h"
	env["SESSION_ABSOLUTE_TTL"] = "720h"

	_, err := platform.LoadConfig(getenvFrom(env))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SESSION_ABSOLUTE_TTL")
}

func TestLoadConfig_PoolIncoerente(t *testing.T) {
	env := validEnv()
	env["DB_MAX_OPEN_CONNS"] = "5"
	env["DB_MAX_IDLE_CONNS"] = "10"

	_, err := platform.LoadConfig(getenvFrom(env))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "DB_MAX_IDLE_CONNS")
}

func TestLoadConfig_CSVIgnoraEspacoEVazio(t *testing.T) {
	env := validEnv()
	env["CORS_ALLOWED_ORIGINS"] = "http://a.com , , http://b.com"

	cfg, err := platform.LoadConfig(getenvFrom(env))
	require.NoError(t, err)
	assert.Equal(t, []string{"http://a.com", "http://b.com"}, cfg.CORSAllowedOrigins)
	assert.Empty(t, cfg.TrustedProxies, "TRUSTED_PROXIES vazio em dev")
}

func TestDBConfig_DSN(t *testing.T) {
	env := validEnv()
	env["DB_HOST"] = "localhost"
	env["DB_PORT"] = "5432"
	env["DB_USER"] = "planograma"
	env["DB_PASSWORD"] = "dev_password"
	env["DB_NAME"] = "planograma_dev"
	env["DB_SSL_MODE"] = "disable"

	cfg, err := platform.LoadConfig(getenvFrom(env))
	require.NoError(t, err)
	assert.Equal(t,
		"postgres://planograma:dev_password@localhost:5432/planograma_dev?sslmode=disable",
		cfg.DB.DSN())
}

// --- F7: travas do DEV_AUTO_LOGIN ---

// Trava 2 do §F7: com o bypass pedido, o bind tem que ser loopback.
//
// Vale mesmo no build sem `-tags dev`, onde a variavel e inerte: se ela aparece no
// ambiente de um binario de producao, isso e configuracao errada e o lugar de
// descobrir e o boot.
func TestLoadConfig_DevAutoLoginExigeLoopback(t *testing.T) {
	aceitos := []string{"127.0.0.1", "::1", "localhost"}
	for _, host := range aceitos {
		t.Run("aceita "+host, func(t *testing.T) {
			env := validEnv()
			env["HTTP_HOST"] = host
			env["DEV_AUTO_LOGIN"] = "dev@planograma.local"

			cfg, err := platform.LoadConfig(getenvFrom(env))
			require.NoError(t, err)
			assert.Equal(t, "dev@planograma.local", cfg.DevAutoLogin)
		})
	}

	recusados := []string{"0.0.0.0", "192.168.1.10", "10.0.0.5", "api.exemplo.com"}
	for _, host := range recusados {
		t.Run("recusa "+host, func(t *testing.T) {
			env := validEnv()
			env["HTTP_HOST"] = host
			env["DEV_AUTO_LOGIN"] = "dev@planograma.local"

			_, err := platform.LoadConfig(getenvFrom(env))
			require.Error(t, err, "bind %s expoe o bypass para a rede", host)
			assert.Contains(t, err.Error(), "DEV_AUTO_LOGIN exige HTTP_HOST em loopback")
		})
	}
}

// Sem a variavel, o bind pode ser qualquer um.
func TestLoadConfig_SemDevAutoLoginBindLivre(t *testing.T) {
	env := validEnv()
	env["HTTP_HOST"] = "0.0.0.0"

	cfg, err := platform.LoadConfig(getenvFrom(env))
	require.NoError(t, err)
	assert.Empty(t, cfg.DevAutoLogin)
}

// As duas travas de config se acumulam num relatorio so.
func TestLoadConfig_ProducaoComDevAutoLoginAcumulaOsErros(t *testing.T) {
	env := validEnv()
	env["ENV"] = "production"
	env["HTTP_HOST"] = "0.0.0.0"
	env["DEV_AUTO_LOGIN"] = "dev@planograma.local"
	env["COOKIE_SECURE"] = "true"
	env["DB_SSL_MODE"] = "require"
	env["LOG_FORMAT"] = "json"
	env["PUBLIC_BASE_URL"] = "https://planograma.example.com"

	_, err := platform.LoadConfig(getenvFrom(env))
	require.Error(t, err)

	ce, ok := platform.AsConfigError(err)
	require.True(t, ok)
	joined := strings.Join(ce.Problems, "\n")
	assert.Contains(t, joined, "DEV_AUTO_LOGIN exige HTTP_HOST em loopback")
	assert.Contains(t, joined, "ENV=production exige DEV_AUTO_LOGIN vazio")
}
