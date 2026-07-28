package middleware

import (
	"net/http"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/platform"
)

// RequirePerm barra a requisicao com 403 quando o ator nao tem a permissao.
//
// Precisa rodar **depois** de Session: sem ator no contexto responde 401, nao
// 403 — "nao sei quem voce e" e diferente de "sei quem voce e e voce nao pode".
//
// Declarada no registro de toda rota mutante. O teste em cmd/api varre a tabela
// de rotas e falha se alguma mutante nao declarar a sua.
func RequirePerm(p authz.Perm) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := authz.ActorFrom(r.Context())
			if !ok {
				platform.WriteError(w, r, derr.Unauthenticated("sessao ausente ou expirada"))
				return
			}
			if !actor.Can(p) {
				platform.WriteError(w, r, derr.Forbidden("sem permissao para esta operacao",
					derr.Detail{Field: "permission", Code: "missing", Message: string(p)}))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
