package platform

import "context"

// Chaves de contexto do request. Ficam aqui, e nao no pacote middleware, porque
// httpx precisa ler o request_id e platform nao pode importar middleware.
type (
	ctxKeyRequestID struct{}
	ctxKeyUserID    struct{}
	ctxKeyClientIP  struct{}
	ctxKeySessionID struct{}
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

// WithClientIP guarda o IP do cliente resolvido pelo middleware RealIP. Fica no
// contexto para que logger e rate limit usem o mesmo valor, decidido em um lugar
// so.
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, ctxKeyClientIP{}, ip)
}

// ClientIP devolve o IP resolvido do cliente, ou "" se o RealIP nao rodou.
func ClientIP(ctx context.Context) string {
	ip, _ := ctx.Value(ctxKeyClientIP{}).(string)
	return ip
}

// WithSessionID guarda o id da sessao atual. A troca de senha usa isso para
// derrubar as outras sessoes e manter a corrente.
func WithSessionID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKeySessionID{}, id)
}

// SessionID devolve o id da sessao atual, ou "" em requisicao anonima.
func SessionID(ctx context.Context) string {
	id, _ := ctx.Value(ctxKeySessionID{}).(string)
	return id
}
