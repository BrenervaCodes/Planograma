package platform

import "context"

// Chaves de contexto do request. Ficam aqui, e nao no pacote middleware, porque
// httpx precisa ler o request_id e platform nao pode importar middleware.
type (
	ctxKeyRequestID struct{}
	ctxKeyUserID    struct{}
)

// WithRequestID devolve um contexto carregando o id do request.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKeyRequestID{}, id)
}

// RequestID devolve o id do request, ou "" fora de um request.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(ctxKeyRequestID{}).(string)
	return id
}

// WithUserID devolve um contexto carregando o id do usuario autenticado.
// Preenchido pelo middleware de sessao (F2); vazio enquanto nao existe sessao.
func WithUserID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKeyUserID{}, id)
}

// UserID devolve o id do usuario autenticado, ou "" se a requisicao e anonima.
func UserID(ctx context.Context) string {
	id, _ := ctx.Value(ctxKeyUserID{}).(string)
	return id
}
