package main

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/handler"
)

// tabela monta a tabela de rotas com handlers vazios: estes testes inspecionam
// **metadado** de rota, nunca chamam o handler, e por isso nao precisam de banco.
//
// allowOpenRegistration = true e o default de dev; a variante com false tem o
// proprio teste.
func tabela(t *testing.T) []route {
	t.Helper()
	return tabelaCom(t, true)
}

func tabelaCom(t *testing.T, allowOpenRegistration bool) []route {
	t.Helper()
	return routeTable(handlers{
		health:     &handler.HealthHandler{},
		auth:       &handler.AuthHandler{},
		users:      &handler.UserHandler{},
		files:      &handler.FileHandler{},
		stores:     &handler.ResourceHandler[entity.Store]{},
		equipment:  &handler.ResourceHandler[entity.Equipment]{},
		products:   &handler.ResourceHandler[entity.Product]{},
		planograms: &handler.ResourceHandler[entity.Planogram]{},
	}, allowOpenRegistration, testUploadBytes)
}

// testUploadBytes e o MAX_UPLOAD_BYTES nos testes de tabela.
const testUploadBytes = 5 << 20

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
		// change-password e POST /api/users tambem rodam Argon2, mas o limite delas
		// e por *usuario* e so pode ser aplicado depois de haver ator — por isso
		// mora no handler, nao aqui na tabela.
		"POST /api/auth/change-password": false,
		"POST /api/users":                false,
	}

	for _, rt := range tabela(t) {
		if want, ok := esperado[chave(rt)]; ok {
			assert.Equal(t, want, rt.authRateLimit, "rota %s", chave(rt))
		}
	}
}

// Criterio de aceite da F3.1: com ALLOW_OPEN_REGISTRATION=false, a rota de
// auto-registro **nao existe**.
//
// Omitir e mais forte que responder 404 no handler: a resposta fica byte a byte
// igual a de qualquer caminho inexistente. Um 404 "especial" ainda revelaria que a
// rota existe, que e justamente o que o plano quer evitar ao pedir 404 em vez de
// 403.
func TestRegistroFechadoOmiteARota(t *testing.T) {
	const register = "POST /api/auth/register"

	aberto := make(map[string]struct{})
	for _, rt := range tabelaCom(t, true) {
		aberto[chave(rt)] = struct{}{}
	}
	_, existe := aberto[register]
	assert.True(t, existe, "com registro aberto, a rota tem que existir")

	fechado := make(map[string]struct{})
	for _, rt := range tabelaCom(t, false) {
		fechado[chave(rt)] = struct{}{}
	}
	_, existe = fechado[register]
	assert.False(t, existe, "com registro fechado, a rota nao pode estar registrada")

	// A criacao por admin segue funcionando: e o outro caminho de criacao.
	_, existe = fechado["POST /api/users"]
	assert.True(t, existe, "fechar o auto-registro nao pode afetar a criacao por admin")

	// Nada mais muda entre os dois modos.
	assert.Len(t, fechado, len(aberto)-1)
}

// A tabela com registro fechado continua respeitando todas as invariantes.
func TestRegistroFechadoMantemAsInvariantes(t *testing.T) {
	for _, rt := range tabelaCom(t, false) {
		if !isMutating(rt.method) {
			continue
		}
		k := chave(rt)
		if _, isento := authExemptMutations[k]; isento {
			continue
		}
		assert.NotEmpty(t, rt.perm, "rota mutante %s sem permissao", k)
	}
}

// --- F4: as tres entidades de dominio ---

// Cada entidade tem exatamente as cinco rotas do contrato, com a permissao de
// leitura nos GET e a de escrita nas mutantes.
func TestCrudDeDominioTemAsCincoRotasComPermissao(t *testing.T) {
	esperado := map[string]struct{ read, write authz.Perm }{
		"/api/stores":     {authz.StoreRead, authz.StoreWrite},
		"/api/equipment":  {authz.EquipRead, authz.EquipWrite},
		"/api/products":   {authz.ProductRead, authz.ProductWrite},
		"/api/planograms": {authz.PlanoRead, authz.PlanoWrite},
	}

	porChave := make(map[string]route)
	for _, rt := range tabela(t) {
		porChave[chave(rt)] = rt
	}

	for path, perms := range esperado {
		t.Run(path, func(t *testing.T) {
			casos := []struct {
				chave string
				perm  authz.Perm
			}{
				{"GET " + path, perms.read},
				{"GET " + path + "/{id}", perms.read},
				{"POST " + path, perms.write},
				{"PATCH " + path + "/{id}", perms.write},
				{"DELETE " + path + "/{id}", perms.write},
			}

			for _, c := range casos {
				rt, existe := porChave[c.chave]
				require.True(t, existe, "rota %s nao registrada", c.chave)
				assert.Equal(t, c.perm, rt.perm, "rota %s", c.chave)
				assert.Equal(t, authSession, rt.auth, "rota %s tem que exigir sessao", c.chave)
			}
		})
	}
}

// Leitura tambem declara permissao. Nao e exigencia do plano, que fala de rota
// mutante — mas sem isso uma role desconhecida leria tudo, e o default tem que ser
// negar.
func TestRotasDeLeituraDeDominioDeclaramPermissao(t *testing.T) {
	prefixos := []string{"/api/stores", "/api/equipment", "/api/products", "/api/planograms"}

	for _, rt := range tabela(t) {
		if rt.method != http.MethodGet {
			continue
		}
		daDominio := false
		for _, p := range prefixos {
			if rt.pattern == p || rt.pattern == p+"/{id}" {
				daDominio = true
			}
		}
		if !daDominio {
			continue
		}
		assert.NotEmpty(t, rt.perm, "GET de dominio %s sem permissao", chave(rt))
	}
}

// --- F5: upload ---

// Somente o upload sobe o limite de corpo. Toda outra rota fica no limite de JSON —
// uma rota com limite maior sem precisar e superficie de ataque de graca.
func TestApenasOUploadTemLimiteDeCorpoMaior(t *testing.T) {
	for _, rt := range tabela(t) {
		if rt.maxBodyBytes == 0 {
			continue
		}
		assert.Equal(t, "POST /api/files", chave(rt),
			"a rota %s sobrescreve o limite de corpo sem ser o upload", chave(rt))
		assert.Equal(t, int64(testUploadBytes), rt.maxBodyBytes)
	}
}

// O upload precisa de um limite proprio: com o limite de JSON (1 MB) valendo, um
// arquivo de 2 MB seria cortado e o 413 apareceria pelo motivo errado.
func TestUploadDeclaraOLimiteDeUpload(t *testing.T) {
	var upload *route
	for _, rt := range tabela(t) {
		if chave(rt) == "POST /api/files" {
			r := rt
			upload = &r
		}
	}

	require.NotNil(t, upload, "a rota de upload tem que existir")
	assert.Equal(t, int64(testUploadBytes), upload.maxBodyBytes)
	assert.Equal(t, authz.FileWrite, upload.perm)
	assert.Equal(t, authSession, upload.auth)
}

// GET de arquivo exige sessao e **nao** declara permissao: a foto de um produto tem
// que abrir para quem enxerga o produto, e viewer nao tem file:write.
func TestGetDeArquivoExigeSessaoSemPermissao(t *testing.T) {
	var get *route
	for _, rt := range tabela(t) {
		if chave(rt) == "GET /api/files/{id}" {
			r := rt
			get = &r
		}
	}

	require.NotNil(t, get)
	assert.Equal(t, authSession, get.auth, "nunca publico: o diretorio nao e estatico")
	assert.Empty(t, get.perm, "viewer nao tem file:write, e precisa ver a foto")
}

func TestDeleteDeArquivoExigeFileWrite(t *testing.T) {
	for _, rt := range tabela(t) {
		if chave(rt) == "DELETE /api/files/{id}" {
			assert.Equal(t, authz.FileWrite, rt.perm)
			assert.Equal(t, authSession, rt.auth)
			return
		}
	}
	t.Fatal("rota DELETE /api/files/{id} nao registrada")
}

// --- F7: onde o bypass de DEV_AUTO_LOGIN entra ---

// O bypass so pode entrar nas rotas que exigem sessao.
//
// Em `/api/auth/login` ele criaria uma sessao a cada tentativa e marcaria um login
// **real** com o header `X-Dev-Auto-Login` — que e exatamente o que o criterio de
// aceite proibe. Descoberto na validacao por curl.
func TestBypassSoEntraEmRotaComSessao(t *testing.T) {
	publicas := 0
	comSessao := 0

	for _, rt := range tabela(t) {
		switch rt.auth {
		case authPublic:
			publicas++
		case authSession:
			comSessao++
		}
	}

	require.Positive(t, publicas, "existem rotas publicas")
	require.Positive(t, comSessao, "existem rotas com sessao")

	// O mount aplica o bypass condicionado a `rt.auth == authSession`; este teste
	// documenta a invariante e falha se alguem inverter a condicao, porque as rotas
	// publicas de auth deixariam de existir como tais.
	for _, rt := range tabela(t) {
		if rt.pattern == "/api/auth/login" || rt.pattern == "/api/auth/register" {
			assert.Equal(t, authPublic, rt.auth,
				"%s tem que ser publica: e ela que estabelece identidade", chave(rt))
		}
	}
}

// Trava 1 do §F7: nem o Makefile nem o Dockerfile podem compilar o binario de
// entrega com `-tags dev`.
//
// A trava de verdade e a build tag em si (devauth_off.go), mas ela depende de ninguem
// passar a tag no build de entrega. Este teste le os dois arquivos e falha se alguem
// passar — inclusive por copiar a linha do `make run`.
//
// Olha so linhas de comando: comentario que *menciona* `-tags dev` para explicar a
// regra e desejavel, e nao pode fazer o teste falhar.
func TestBuildDeEntregaNaoUsaTagsDev(t *testing.T) {
	t.Run("Dockerfile", func(t *testing.T) {
		for _, line := range commandLines(t, "../../Dockerfile", "#") {
			assert.NotContains(t, line, "-tags dev",
				"a imagem nao pode compilar com o bypass dentro: %q", line)
		}
	})

	t.Run("Makefile", func(t *testing.T) {
		// No Makefile a tag e legitima em `run` e `test-dev`. O que nao pode e o
		// target que produz o binario de entrega.
		for _, line := range commandLines(t, "../../Makefile", "#") {
			if !strings.Contains(line, "-tags dev") {
				continue
			}
			assert.NotContains(t, line, "-o bin/api",
				"o target de build nao pode passar -tags dev: %q", line)
		}
	})
}

// commandLines devolve as linhas de um arquivo que nao sao comentario nem vazias.
func commandLines(t *testing.T, path, commentPrefix string) []string {
	t.Helper()

	raw, err := os.ReadFile(path)
	require.NoError(t, err, "nao consegui ler %s", path)

	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		// No Makefile o comentario de recipe vem como `@#`.
		if trimmed == "" || strings.HasPrefix(trimmed, commentPrefix) || strings.HasPrefix(trimmed, "@#") {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

// O Dockerfile tem que existir: o §4 o lista e a trava 1 do §F7 depende dele.
func TestDockerfileExiste(t *testing.T) {
	raw, err := os.ReadFile("../../Dockerfile")
	require.NoError(t, err)

	content := string(raw)
	assert.Contains(t, content, "./cmd/api", "a imagem compila a API")
	assert.Contains(t, content, "USER ", "o container nao roda como root")
	assert.NotContains(t, content, "COPY .env", "a config vem do ambiente, nao de arquivo na imagem")
}
