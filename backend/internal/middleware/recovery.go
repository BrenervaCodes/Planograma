package middleware

import (
	"fmt"
	"net/http"
	"runtime/debug"

	"github.com/rs/zerolog"

	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/platform"
)

// Recovery converte panic em 500 generico, registrando o stack trace com o
// request_id. Sem isso um panic derruba a conexao sem resposta e, dependendo do
// caso, o processo inteiro.
func Recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// O logger e derivado antes do defer: dentro dele, re-derivar do contexto
		// esconde a dependencia e o contextcheck reclama com razao.
		log := zerolog.Ctx(r.Context())

		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			// http.ErrAbortHandler e o jeito documentado de abortar uma resposta
			// de proposito; engolir isso mascara cancelamento normal.
			if rec == http.ErrAbortHandler { //nolint:errorlint // sentinela de panic, nao erro encadeado
				panic(rec)
			}

			log.Error().
				Interface("panic", rec).
				Bytes("stack", debug.Stack()).
				Msg("panic recuperado no handler")

			platform.WriteError(w, r, derr.Internal("panic no handler", fmt.Errorf("%v", rec)))
		}()

		next.ServeHTTP(w, r)
	})
}
