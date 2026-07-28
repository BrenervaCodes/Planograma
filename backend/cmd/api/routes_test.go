package main

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/handler"
)

// tabela monta a tabela de rotas com handlers vazios: estes testes inspecionam
// **metadado** de rota, nunca chamam o handler, e por isso nao precisam de banco.
func tabela(t *testing.T) []route {
	t.Helper()
	return routeTable(&handler.HealthHandler{}, &handler.AuthHandler{}, &handler.UserHandler{})
}

func chave(rt route) string { return rt.method + " " + rt.pattern }

// Criterio de aceite da F3: um teste que percorre a tabela de rotas e falha se
// alguma rota mutante nao declarar RequirePerm.
//
// Este e o teste que pega a rota nova esquecida — o caso que code review deixa
// passar porque o diff parece inofensivo.
func TestRotasMutantesDeclaramPermissao(t *testing.T) {
	for _, rt := range tabela(t) {
		if !isMutating(rt.method) {
			continue
		}
		k := chave(rt)

		if motivo, isento := authExemptMutations[k]; isento {
			assert.NotEmpty(t, motivo, "a isencao de %s precisa de um motivo escrito", k)
			continue
		}

		assert.NotEmpty(t, rt.perm,
			"a rota mutante %s nao declara permissao; adicione a perm ou justifique em authExemptMutations", k)
	}
}

// A lista de isencoes nao pode apodrecer: cada entrada tem que corresponder a uma
// rota mutante que existe de verdade.
func TestIsencoesCorrespondemARotasReais(t *testing.T) {
	mutantes := make(map[string]struct{})
	for _, rt := range tabela(t) {
		if isMutating(rt.method) {
			mutantes[chave(rt)] = struct{}{}
		}
	}

	for k := range authExemptMutations {
		_, existe := mutantes[k]
		assert.True(t, existe,
			"authExemptMutations tem %q, que nao e uma rota mutante da tabela", k)
	}
}

// Permissao sem sessao e combinacao sem sentido: RequirePerm sem ator no contexto
// responde 401, entao a rota nunca seria de fato autorizada.
func TestRotaComPermissaoExigeSessao(t *testing.T) {
	for _, rt := range tabela(t) {
		if rt.perm == "" {
			continue
		}
		assert.Equal(t, authSession, rt.auth,
			"a rota %s declara permissao mas nao exige sessao", chave(rt))
	}
}

func TestRotaPublicaNaoDeclaraPermissao(t *testing.T) {
	for _, rt := range tabela(t) {
		if rt.auth != authPublic {
			continue
		}
		assert.Empty(t, rt.perm,
			"a rota publica %s declara permissao, o que nunca seria avaliado", chave(rt))
	}
}

// Rota duplicada faz o chi entrar em panico no boot. Melhor falhar aqui.
func TestSemRotaDuplicada(t *testing.T) {
	visto := make(map[string]struct{})
	for _, rt := range tabela(t) {
		k := chave(rt)
		_, dup := visto[k]
		require.False(t, dup, "rota duplicada na tabela: %s", k)
		visto[k] = struct{}{}
	}
}

func TestTodaRotaTemHandlerEMetodoConhecido(t *testing.T) {
	metodos := map[string]struct{}{
		http.MethodGet: {}, http.MethodPost: {},
		http.MethodPatch: {}, http.MethodPut: {}, http.MethodDelete: {},
	}

	rotas := tabela(t)
	require.NotEmpty(t, rotas)

	for _, rt := range rotas {
		assert.NotNil(t, rt.handler, "rota %s sem handler", chave(rt))
		_, ok := metodos[rt.method]
		assert.True(t, ok, "rota %s usa metodo desconhecido %q", chave(rt), rt.method)
		assert.NotEmpty(t, rt.pattern)
	}
}

// So os probes ficam fora do rate limit global. Qualquer outra rota fora dele
// seria um caminho sem teto de requisicao.
func TestApenasProbesForaDoRateLimitGlobal(t *testing.T) {
	permitidas := map[string]struct{}{
		"GET /api/health":  {},
		"GET /api/ready":   {},
		"GET /api/version": {},
	}

	for _, rt := range tabela(t) {
		if !rt.skipGlobalRateLimit {
			continue
		}
		_, ok := permitidas[chave(rt)]
		assert.True(t, ok, "a rota %s esta fora do rate limit global sem ser um probe", chave(rt))
	}
}

// As rotas que rodam Argon2 tem que ter o limite de auth: cada chamada custa
// ~100 ms e 64 MiB, e o limite global de 600/min nao protege contra isso.
func TestRotasComArgon2TemLimiteDeAuth(t *testing.T) {
	esperado := map[string]bool{
		"POST /api/auth/register": true,
		"POST /api/auth/login":    true,
		// change-password tambem roda Argon2, mas o limite dela e por *usuario* e
		// so pode ser aplicado depois de haver ator — por isso mora no handler, nao
		// aqui na tabela.
		"POST /api/auth/change-password": false,
	}

	for _, rt := range tabela(t) {
		if want, ok := esperado[chave(rt)]; ok {
			assert.Equal(t, want, rt.authRateLimit, "rota %s", chave(rt))
		}
	}
}
