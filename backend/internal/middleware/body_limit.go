package middleware

import "net/http"

// BodyLimit envolve o corpo em http.MaxBytesReader.
//
// Sem isso, um POST de 2 GB e lido inteiro na memoria antes de qualquer
// validacao. O MaxBytesReader corta a leitura e faz o decode falhar, o que o
// handler traduz em 400 (ou 413, quando reconhece o estouro).
func BodyLimit(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			}
			next.ServeHTTP(w, r)
		})
	}
}
