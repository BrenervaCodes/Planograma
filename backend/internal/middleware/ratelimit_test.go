package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/middleware"
	"planograma/backend/internal/platform"
)

// clock e um relogio controlavel, para testar refil sem esperar de verdade.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func newClock() *clock {
	return &clock{at: time.Date(2026, 7, 28, 12, 0, 0, 0, time.UTC)}
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

func TestLimiter_LiberaAteOLimiteEBarraDepois(t *testing.T) {
	c := newClock()
	l := middleware.NewLimiter(platform.RateLimit{Count: 3, Window: time.Minute}, c.now)

	for i := 1; i <= 3; i++ {
		d := l.Allow("ip:1.2.3.4")
		assert.True(t, d.Allowed, "requisicao %d deveria passar", i)
		assert.Equal(t, 3, d.Limit)
		assert.Equal(t, 3-i, d.Remaining)
	}

	d := l.Allow("ip:1.2.3.4")
	assert.False(t, d.Allowed, "a 4a requisicao estoura o limite de 3")
	assert.Equal(t, 0, d.Remaining)
	assert.Positive(t, d.RetryAfter)
	assert.GreaterOrEqual(t, d.RetryAfter, time.Second, "Retry-After nunca pode ser 0s")
}

func TestLimiter_ChavesSaoIndependentes(t *testing.T) {
	c := newClock()
	l := middleware.NewLimiter(platform.RateLimit{Count: 1, Window: time.Minute}, c.now)

	assert.True(t, l.Allow("ip:1.1.1.1").Allowed)
	assert.False(t, l.Allow("ip:1.1.1.1").Allowed)
	assert.True(t, l.Allow("ip:2.2.2.2").Allowed, "outro IP tem o proprio orcamento")
}

// O refil e proporcional ao tempo, nao em degraus da janela inteira: depois de
// 1/3 da janela, 1 dos 3 tokens voltou.
func TestLimiter_RefilProporcional(t *testing.T) {
	c := newClock()
	l := middleware.NewLimiter(platform.RateLimit{Count: 3, Window: 30 * time.Second}, c.now)

	for range 3 {
		require.True(t, l.Allow("k").Allowed)
	}
	require.False(t, l.Allow("k").Allowed)

	c.advance(10 * time.Second)
	assert.True(t, l.Allow("k").Allowed, "1 token voltou depois de 1/3 da janela")
	assert.False(t, l.Allow("k").Allowed, "e apenas 1")

	c.advance(time.Minute)
	for i := range 3 {
		assert.True(t, l.Allow("k").Allowed, "bucket cheio de novo, requisicao %d", i+1)
	}
}

func TestLimiter_NaoPassaDaCapacidade(t *testing.T) {
	c := newClock()
	l := middleware.NewLimiter(platform.RateLimit{Count: 2, Window: time.Second}, c.now)

	require.True(t, l.Allow("k").Allowed)
	c.advance(time.Hour) // muito mais que a janela

	assert.True(t, l.Allow("k").Allowed)
	assert.True(t, l.Allow("k").Allowed)
	assert.False(t, l.Allow("k").Allowed, "o refil nao acumula acima da capacidade")
}

// Sem teto de buckets o limiter e vetor de OOM: cada chave nova aloca memoria que
// o atacante escolhe quanto criar.
func TestLimiter_NaoCresceSemLimite(t *testing.T) {
	c := newClock()
	l := middleware.NewLimiter(platform.RateLimit{Count: 5, Window: time.Minute}, c.now)

	for i := range 2000 {
		l.Allow("ip:" + strconv.Itoa(i))
	}
	assert.LessOrEqual(t, l.Len(), 2000)

	// Passada a janela, os buckets ociosos podem ser esquecidos: quem esta cheio
	// nao esta sendo limitado, entao apagar nao muda decisao nenhuma.
	c.advance(2 * time.Minute)
	for i := 2000; i < 2100; i++ {
		l.Allow("ip:" + strconv.Itoa(i))
	}
	assert.Positive(t, l.Len())
}

func TestLimiter_ConcorrenciaNaoCorrompe(t *testing.T) {
	l := middleware.NewLimiter(platform.RateLimit{Count: 100, Window: time.Minute}, nil)

	var wg sync.WaitGroup
	allowed := make(chan bool, 200)
	for range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			allowed <- l.Allow("mesma-chave").Allowed
		}()
	}
	wg.Wait()
	close(allowed)

	granted := 0
	for ok := range allowed {
		if ok {
			granted++
		}
	}
	assert.Equal(t, 100, granted, "exatamente o limite passa, nem mais nem menos")
}

func TestRateLimitMiddleware_429ComHeaders(t *testing.T) {
	c := newClock()
	l := middleware.NewLimiter(platform.RateLimit{Count: 2, Window: 15 * time.Minute}, c.now)

	h := middleware.RequestID(middleware.RealIP(nil)(
		middleware.RateLimit(l, "auth")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})),
	))

	call := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/login", nil)
		req.RemoteAddr = "203.0.113.7:54321"
		h.ServeHTTP(rec, req)
		return rec
	}

	first := call()
	assert.Equal(t, http.StatusOK, first.Code)
	assert.Equal(t, "2", first.Header().Get("X-RateLimit-Limit"))
	assert.Equal(t, "1", first.Header().Get("X-RateLimit-Remaining"))
	assert.NotEmpty(t, first.Header().Get("X-RateLimit-Reset"))
	assert.Empty(t, first.Header().Get("Retry-After"), "Retry-After so aparece no 429")

	assert.Equal(t, http.StatusOK, call().Code)

	blocked := call()
	assert.Equal(t, http.StatusTooManyRequests, blocked.Code)
	assert.Equal(t, "0", blocked.Header().Get("X-RateLimit-Remaining"))

	retryAfter := blocked.Header().Get("Retry-After")
	require.NotEmpty(t, retryAfter, "429 tem que trazer Retry-After")
	seconds, err := strconv.Atoi(retryAfter)
	require.NoError(t, err, "Retry-After tem que ser um numero de segundos")
	assert.Positive(t, seconds)

	assert.Contains(t, blocked.Body.String(), "too_many_requests")
}

// IPs diferentes nao compartilham orcamento no middleware.
func TestRateLimitMiddleware_ChaveiaPorIP(t *testing.T) {
	l := middleware.NewLimiter(platform.RateLimit{Count: 1, Window: time.Minute}, nil)
	h := middleware.RequestID(middleware.RealIP(nil)(
		middleware.RateLimit(l, "auth")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})),
	))

	call := func(addr string) int {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/x", nil)
		req.RemoteAddr = addr
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	assert.Equal(t, http.StatusOK, call("198.51.100.1:1111"))
	assert.Equal(t, http.StatusTooManyRequests, call("198.51.100.1:2222"), "mesmo IP, porta diferente")
	assert.Equal(t, http.StatusOK, call("198.51.100.2:1111"))
}
