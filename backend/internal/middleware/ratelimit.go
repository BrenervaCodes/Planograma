package middleware

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/platform"
)

// defaultMaxBuckets e o teto de chaves rastreadas por limiter.
//
// Sem teto, o limiter e um vetor de OOM: cada IP novo (ou cada e-mail inventado)
// aloca um bucket que nunca sai da memoria, e o atacante escolhe quantos criar.
const defaultMaxBuckets = 50_000

// Limiter e um token bucket in-memory, por chave, protegido por mutex.
//
// In-memory de proposito: o §2 decidiu nao ter Redis. A consequencia aceita e que
// o limite e por processo — com duas instancias, o limite efetivo dobra.
type Limiter struct {
	limit      int
	window     time.Duration
	maxBuckets int
	now        func() time.Time

	mu       sync.Mutex
	buckets  map[string]*bucket
	overflow *bucket
}

// bucket guarda tokens fracionarios para o refil ser proporcional ao tempo, e
// nao em degraus da janela inteira.
type bucket struct {
	tokens   float64
	lastSeen time.Time
}

// Decision e o resultado de uma consulta ao limiter, com o que vai nos headers.
type Decision struct {
	Allowed    bool
	Limit      int
	Remaining  int
	Reset      time.Time
	RetryAfter time.Duration
}

// NewLimiter monta o limiter. policy vem de RATE_LIMIT_AUTH / RATE_LIMIT_GLOBAL.
func NewLimiter(policy platform.RateLimit, now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	return &Limiter{
		limit:      policy.Count,
		window:     policy.Window,
		maxBuckets: defaultMaxBuckets,
		now:        now,
		buckets:    make(map[string]*bucket),
	}
}

// Allow consome um token da chave.
func (l *Limiter) Allow(key string) Decision {
	now := l.now()
	refillPerSecond := float64(l.limit) / l.window.Seconds()

	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= l.maxBuckets {
			l.sweepLocked(now)
		}
		if len(l.buckets) >= l.maxBuckets {
			// Ainda no teto: todo mundo novo cai em um bucket compartilhado. E
			// mais restritivo do que o correto, mas continua limitando sem
			// crescer a memoria — e melhor que liberar tudo ou negar tudo.
			b = l.overflowLocked(now)
		} else {
			b = &bucket{tokens: float64(l.limit), lastSeen: now}
			l.buckets[key] = b
		}
	}

	// Refil proporcional ao tempo decorrido, limitado a capacidade.
	elapsed := now.Sub(b.lastSeen).Seconds()
	if elapsed > 0 {
		b.tokens = minFloat(float64(l.limit), b.tokens+elapsed*refillPerSecond)
	}
	b.lastSeen = now

	if b.tokens < 1 {
		// Quanto falta para juntar um token inteiro.
		missing := 1 - b.tokens
		retryAfter := time.Duration(missing / refillPerSecond * float64(time.Second))
		if retryAfter < time.Second {
			retryAfter = time.Second
		}
		return Decision{
			Allowed:    false,
			Limit:      l.limit,
			Remaining:  0,
			Reset:      now.Add(retryAfter),
			RetryAfter: retryAfter,
		}
	}

	b.tokens--
	// Tempo para o bucket voltar ao maximo.
	full := time.Duration((float64(l.limit) - b.tokens) / refillPerSecond * float64(time.Second))
	return Decision{
		Allowed:   true,
		Limit:     l.limit,
		Remaining: int(b.tokens),
		Reset:     now.Add(full),
	}
}

// sweepLocked remove buckets ja cheios e sem uso recente: quem esta cheio nao
// esta sendo limitado, entao esquecer nao muda decisao nenhuma.
func (l *Limiter) sweepLocked(now time.Time) {
	cutoff := now.Add(-l.window)
	for key, b := range l.buckets {
		if b.lastSeen.Before(cutoff) {
			delete(l.buckets, key)
		}
	}
}

func (l *Limiter) overflowLocked(now time.Time) *bucket {
	if l.overflow == nil {
		l.overflow = &bucket{tokens: float64(l.limit), lastSeen: now}
	}
	return l.overflow
}

// Len devolve quantas chaves estao rastreadas. Existe para os testes.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

// RateLimit aplica o limiter por IP do cliente.
func RateLimit(l *Limiter, keyPrefix string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			d := l.Allow(keyPrefix + ":ip:" + clientIP(r))
			WriteRateLimitHeaders(w, d)
			if !d.Allowed {
				platform.WriteError(w, r, TooManyRequests(d))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// WriteRateLimitHeaders escreve os headers informativos, e o Retry-After quando
// a requisicao foi barrada.
func WriteRateLimitHeaders(w http.ResponseWriter, d Decision) {
	h := w.Header()
	h.Set("X-RateLimit-Limit", strconv.Itoa(d.Limit))
	h.Set("X-RateLimit-Remaining", strconv.Itoa(d.Remaining))
	h.Set("X-RateLimit-Reset", strconv.FormatInt(d.Reset.Unix(), 10))
	if !d.Allowed {
		h.Set("Retry-After", strconv.Itoa(int(d.RetryAfter.Round(time.Second).Seconds())))
	}
}

// TooManyRequests monta o erro de 429.
func TooManyRequests(d Decision) error {
	// Sem override de Code: `too_many_requests`, o padrao do Kind, ja diz tudo.
	return &derr.Error{
		Kind: derr.KindTooManyRequests,
		Msg:  "Muitas tentativas. Aguarde alguns instantes e tente novamente.",
		Details: []derr.Detail{{
			Field: "retry_after_seconds",
			Code:  "rate_limited",
			Count: int64(d.RetryAfter.Round(time.Second).Seconds()),
		}},
	}
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
