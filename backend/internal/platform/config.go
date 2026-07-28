package platform

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

const (
	// EnvProduction ativa as travas extras de configuracao.
	EnvProduction = "production"

	// secretMinBytes e o tamanho minimo de SESSION_SECRET e PASSWORD_PEPPER.
	secretMinBytes = 32

	// placeholderMarker: qualquer segredo que contenha isto e recusado, para o
	// .env.example nunca virar producao por acidente.
	placeholderMarker = "CHANGE_ME"
)

// Config e a configuracao inteira do processo, carregada do ambiente uma unica
// vez no boot. Depois disso e imutavel: nada le os.Getenv fora daqui.
type Config struct {
	Env       string
	HTTPHost  string
	HTTPPort  int
	LogLevel  string
	LogFormat string

	DB DBConfig

	SessionSecret      string
	SessionTTL         time.Duration
	SessionAbsoluteTTL time.Duration
	PasswordPepper     string
	CookieSecure       bool
	CookieSameSite     string

	// PublicBaseURL e a base absoluta que a API usa para montar URL na resposta
	// (o `file_url` do upload). Absoluta porque o front roda em outra origem.
	PublicBaseURL string

	CORSAllowedOrigins []string
	// TrustedProxies e parseado no boot: so quando o peer da conexao esta em uma
	// destas faixas o X-Forwarded-For e levado em conta.
	TrustedProxies   []netip.Prefix
	MaxJSONBodyBytes int64
	MaxUploadBytes   int64
	UploadDir        string

	RateLimitAuth   RateLimit
	RateLimitGlobal RateLimit

	AllowOpenRegistration bool

	DevAutoLogin         string
	DevSeedAdminEmail    string
	DevSeedAdminPassword string
}

// DBConfig agrupa conexao e pool do Postgres.
type DBConfig struct {
	Host            string
	Port            int
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

// DSN monta a string de conexao. Usada tambem pelo `make migrate` (goose).
func (d DBConfig) DSN() string {
	return fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=%s",
		d.User, d.Password, net.JoinHostPort(d.Host, strconv.Itoa(d.Port)), d.Name, d.SSLMode)
}

// RateLimit e uma policy de token bucket: Count requisicoes por Window.
type RateLimit struct {
	Count  int
	Window time.Duration
}

func (r RateLimit) String() string { return fmt.Sprintf("%d/%s", r.Count, r.Window) }

// ConfigError lista *todos* os problemas de configuracao encontrados. Falhar no
// primeiro erro obriga a subir o processo uma vez por variavel errada.
type ConfigError struct {
	Problems []string
}

func (e *ConfigError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "configuracao invalida (%d problema(s)):", len(e.Problems))
	for _, p := range e.Problems {
		b.WriteString("\n  - ")
		b.WriteString(p)
	}
	return b.String()
}

// Getenv abstrai a fonte das variaveis, para os testes nao mexerem no ambiente
// do processo.
type Getenv func(key string) string

// LoadConfig monta a Config a partir de getenv, acumulando todos os erros.
func LoadConfig(getenv Getenv) (Config, error) {
	l := &loader{getenv: getenv}

	cfg := Config{
		Env:       strings.ToLower(l.str("ENV", "development")),
		HTTPHost:  l.str("HTTP_HOST", "127.0.0.1"),
		HTTPPort:  l.port("HTTP_PORT", 8080),
		LogLevel:  l.enum("LOG_LEVEL", "info", "trace", "debug", "info", "warn", "error"),
		LogFormat: l.enum("LOG_FORMAT", "json", "console", "json"),

		DB: DBConfig{
			Host:            l.str("DB_HOST", "localhost"),
			Port:            l.port("DB_PORT", 5432),
			User:            l.str("DB_USER", "planograma"),
			Password:        l.str("DB_PASSWORD", ""),
			Name:            l.str("DB_NAME", "planograma_dev"),
			SSLMode:         l.enum("DB_SSL_MODE", "disable", "disable", "require", "verify-ca", "verify-full"),
			MaxOpenConns:    l.intPositive("DB_MAX_OPEN_CONNS", 25),
			MaxIdleConns:    l.intPositive("DB_MAX_IDLE_CONNS", 5),
			ConnMaxLifetime: l.duration("DB_CONN_MAX_LIFETIME", 30*time.Minute),
		},

		SessionSecret:      l.secret("SESSION_SECRET"),
		SessionTTL:         l.duration("SESSION_TTL", 168*time.Hour),
		SessionAbsoluteTTL: l.duration("SESSION_ABSOLUTE_TTL", 720*time.Hour),
		PasswordPepper:     l.secret("PASSWORD_PEPPER"),
		CookieSecure:       l.boolean("COOKIE_SECURE", false),
		CookieSameSite:     l.enum("COOKIE_SAMESITE", "strict", "strict", "lax", "none"),

		PublicBaseURL:      l.str("PUBLIC_BASE_URL", ""),
		CORSAllowedOrigins: l.csv("CORS_ALLOWED_ORIGINS", "http://localhost:5173"),
		TrustedProxies:     l.prefixes("TRUSTED_PROXIES"),
		MaxJSONBodyBytes:   l.bytes("MAX_JSON_BODY_BYTES", 1<<20),
		MaxUploadBytes:     l.bytes("MAX_UPLOAD_BYTES", 5<<20),
		UploadDir:          l.str("UPLOAD_DIR", "./.data/uploads"),

		RateLimitAuth:   l.rateLimit("RATE_LIMIT_AUTH", RateLimit{Count: 20, Window: 15 * time.Minute}),
		RateLimitGlobal: l.rateLimit("RATE_LIMIT_GLOBAL", RateLimit{Count: 600, Window: time.Minute}),

		AllowOpenRegistration: l.boolean("ALLOW_OPEN_REGISTRATION", true),

		DevAutoLogin:         strings.TrimSpace(l.str("DEV_AUTO_LOGIN", "")),
		DevSeedAdminEmail:    l.str("DEV_SEED_ADMIN_EMAIL", "dev@planograma.local"),
		DevSeedAdminPassword: l.str("DEV_SEED_ADMIN_PASSWORD", ""),
	}

	if cfg.SessionAbsoluteTTL > 0 && cfg.SessionTTL > cfg.SessionAbsoluteTTL {
		l.fail("SESSION_TTL (%s) nao pode ser maior que SESSION_ABSOLUTE_TTL (%s)",
			cfg.SessionTTL, cfg.SessionAbsoluteTTL)
	}
	if cfg.DB.MaxIdleConns > cfg.DB.MaxOpenConns {
		l.fail("DB_MAX_IDLE_CONNS (%d) nao pode ser maior que DB_MAX_OPEN_CONNS (%d)",
			cfg.DB.MaxIdleConns, cfg.DB.MaxOpenConns)
	}

	// Default derivado do bind, com um cuidado: HTTP_HOST e o endereco de **bind**,
	// nao o host pelo qual o navegador chega. Um `file_url` em 127.0.0.1 enquanto a
	// pagina esta em localhost e outra origem para o navegador, o cookie de sessao
	// nao acompanha o <img src>, e a imagem volta 401. Por isso os literais de
	// loopback e wildcard viram `localhost`.
	//
	// Atras de proxy o valor tem que ser explicito, senao o file_url aponta para o
	// host interno.
	if cfg.PublicBaseURL == "" {
		host := cfg.HTTPHost
		switch host {
		case "127.0.0.1", "0.0.0.0", "::1", "::", "":
			host = "localhost"
		}
		cfg.PublicBaseURL = "http://" + net.JoinHostPort(host, strconv.Itoa(cfg.HTTPPort))
	}
	cfg.PublicBaseURL = strings.TrimRight(cfg.PublicBaseURL, "/")
	if !strings.HasPrefix(cfg.PublicBaseURL, "http://") && !strings.HasPrefix(cfg.PublicBaseURL, "https://") {
		l.fail("PUBLIC_BASE_URL=%q precisa comecar com http:// ou https://", cfg.PublicBaseURL)
	}

	cfg.checkDevAutoLogin(l)
	cfg.checkProduction(l)

	if len(l.problems) > 0 {
		return Config{}, &ConfigError{Problems: l.problems}
	}
	return cfg, nil
}

// checkDevAutoLogin e a trava 2 do §F7: com o bypass pedido, o bind tem que ser
// loopback.
//
// Vale mesmo em build sem `-tags dev`, onde a variavel e inerte: se ela aparece no
// ambiente de um binario de producao, isso e configuracao errada e o lugar de
// descobrir e o boot — nao um incidente.
func (c Config) checkDevAutoLogin(l *loader) {
	if c.DevAutoLogin == "" {
		return
	}
	if !isLoopback(c.HTTPHost) {
		l.fail("DEV_AUTO_LOGIN exige HTTP_HOST em loopback (127.0.0.1, ::1 ou localhost); recebido %q",
			c.HTTPHost)
	}
}

// isLoopback diz se o bind so aceita conexao da propria maquina.
func isLoopback(host string) bool {
	if host == "localhost" || host == "" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return addr.IsLoopback()
}

// IsProduction diz se as travas de producao valem.
func (c Config) IsProduction() bool { return c.Env == EnvProduction }

// Addr e o endereco de bind do servidor HTTP.
func (c Config) Addr() string { return net.JoinHostPort(c.HTTPHost, strconv.Itoa(c.HTTPPort)) }

// checkProduction aplica as exigencias extras de ENV=production. Sao verificadas
// aqui, e nao no deploy, porque um cookie sem Secure em producao e uma sessao
// vazando em texto claro.
func (c Config) checkProduction(l *loader) {
	if !c.IsProduction() {
		return
	}
	if !c.CookieSecure {
		l.fail("ENV=production exige COOKIE_SECURE=true")
	}
	if c.DB.SSLMode == "disable" {
		l.fail("ENV=production exige DB_SSL_MODE diferente de disable")
	}
	if c.LogFormat != "json" {
		l.fail("ENV=production exige LOG_FORMAT=json (recebido %q)", c.LogFormat)
	}
	if c.DevAutoLogin != "" {
		l.fail("ENV=production exige DEV_AUTO_LOGIN vazio (recebido %q)", c.DevAutoLogin)
	}
	if strings.HasPrefix(c.PublicBaseURL, "http://") {
		l.fail("ENV=production exige PUBLIC_BASE_URL em https (recebido %q)", c.PublicBaseURL)
	}
}

// loader acumula problemas em vez de abortar no primeiro.
type loader struct {
	getenv   Getenv
	problems []string
}

func (l *loader) fail(format string, args ...any) {
	l.problems = append(l.problems, fmt.Sprintf(format, args...))
}

func (l *loader) raw(key string) string { return strings.TrimSpace(l.getenv(key)) }

func (l *loader) str(key, def string) string {
	if v := l.raw(key); v != "" {
		return v
	}
	return def
}

func (l *loader) enum(key, def string, allowed ...string) string {
	v := strings.ToLower(l.str(key, def))
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	l.fail("%s=%q invalido; valores aceitos: %s", key, v, strings.Join(allowed, ", "))
	return def
}

func (l *loader) intPositive(key string, def int) int {
	v := l.raw(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		l.fail("%s=%q nao e um inteiro", key, v)
		return def
	}
	if n <= 0 {
		l.fail("%s=%d precisa ser maior que zero", key, n)
		return def
	}
	return n
}

func (l *loader) port(key string, def int) int {
	n := l.intPositive(key, def)
	if n > 65535 {
		l.fail("%s=%d fora da faixa de portas (1-65535)", key, n)
		return def
	}
	return n
}

func (l *loader) bytes(key string, def int64) int64 {
	v := l.raw(key)
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		l.fail("%s=%q nao e um inteiro de bytes", key, v)
		return def
	}
	if n <= 0 {
		l.fail("%s=%d precisa ser maior que zero", key, n)
		return def
	}
	return n
}

func (l *loader) boolean(key string, def bool) bool {
	v := l.raw(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		l.fail("%s=%q nao e booleano (use true/false)", key, v)
		return def
	}
	return b
}

func (l *loader) duration(key string, def time.Duration) time.Duration {
	v := l.raw(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		l.fail("%s=%q nao e uma duracao (ex.: 168h, 30m, 90s)", key, v)
		return def
	}
	if d <= 0 {
		l.fail("%s=%q precisa ser positivo", key, v)
		return def
	}
	return d
}

func (l *loader) csv(key, def string) []string {
	v := l.str(key, def)
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// prefixes interpreta uma lista de IPs ou CIDRs. Um IP solto vira um prefixo /32
// ou /128. Valor invalido falha no boot, e nao silenciosamente na primeira
// requisicao atras de proxy.
func (l *loader) prefixes(key string) []netip.Prefix {
	raw := l.csv(key, "")
	if len(raw) == 0 {
		return nil
	}
	out := make([]netip.Prefix, 0, len(raw))
	for _, item := range raw {
		if p, err := netip.ParsePrefix(item); err == nil {
			out = append(out, p)
			continue
		}
		addr, err := netip.ParseAddr(item)
		if err != nil {
			l.fail("%s: %q nao e um IP nem um CIDR valido", key, item)
			continue
		}
		out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return out
}

// secret exige presenca, tamanho minimo e ausencia do marcador de placeholder.
func (l *loader) secret(key string) string {
	v := l.raw(key)
	switch {
	case v == "":
		l.fail("%s e obrigatorio (minimo %d bytes); rode `make gen-secrets`", key, secretMinBytes)
	case strings.Contains(strings.ToUpper(v), placeholderMarker):
		l.fail("%s ainda contem %s; rode `make gen-secrets`", key, placeholderMarker)
	case len([]byte(v)) < secretMinBytes:
		l.fail("%s tem %d bytes, minimo %d", key, len([]byte(v)), secretMinBytes)
	}
	return v
}

// rateLimit interpreta "20/15m".
func (l *loader) rateLimit(key string, def RateLimit) RateLimit {
	v := l.raw(key)
	if v == "" {
		return def
	}
	count, window, ok := strings.Cut(v, "/")
	if !ok {
		l.fail("%s=%q invalido; use <requisicoes>/<janela>, ex.: 20/15m", key, v)
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(count))
	if err != nil || n <= 0 {
		l.fail("%s=%q: %q nao e um numero positivo de requisicoes", key, v, count)
		return def
	}
	d, err := time.ParseDuration(strings.TrimSpace(window))
	if err != nil || d <= 0 {
		l.fail("%s=%q: %q nao e uma janela valida (ex.: 15m, 1m)", key, v, window)
		return def
	}
	return RateLimit{Count: n, Window: d}
}

// AsConfigError extrai o *ConfigError de err, se houver.
func AsConfigError(err error) (*ConfigError, bool) {
	var ce *ConfigError
	ok := errors.As(err, &ce)
	return ce, ok
}
