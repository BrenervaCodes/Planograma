package middleware

import "net/http"

// SecurityHeaders aplica os headers de defesa em toda resposta.
//
// X-XSS-Protection nao entra de proposito: e obsoleto, ignorado pelos navegadores
// atuais, e em versoes antigas do Chrome o filtro dele chegou a *criar*
// vulnerabilidade. O CSP e o controle que vale.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data: blob:; object-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
