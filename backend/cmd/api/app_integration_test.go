//go:build integration

// Testes de integracao HTTP: a pilha inteira (chi + middlewares + handlers +
// services + repositories) contra o Postgres real.
//
// Moram no pacote `main` porque a tabela de rotas mora aqui. Um teste que
// varresse a tabela de outro pacote teria que reconstrui-la, e uma copia da
// coisa sob teste envelhece em silencio — foi exatamente o que aconteceu na F6
// com um helper que reimplementava a query do repository e passava medindo a
// coisa errada.
package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/middleware"
	"planograma/backend/internal/platform"
	"planograma/backend/internal/testsupport/pgtest"
)

// senhaDeTeste tem 12+ caracteres, o minimo do backend.
const senhaDeTeste = "SenhaDeTeste123"

// app e a aplicacao montada para um teste: router real, banco real, e o buffer
// onde o log foi escrito.
type app struct {
	router http.Handler
	db     *gorm.DB
	logs   *bufferSincronizado
}

// bufferSincronizado existe porque o logger escreve de dentro dos handlers e o
// teste le de fora. Sem o mutex o `-race` acusa, com razao.
type bufferSincronizado struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *bufferSincronizado) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *bufferSincronizado) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// novoApp levanta a aplicacao contra o banco de teste limpo.
func novoApp(t *testing.T) *app {
	t.Helper()

	db := pgtest.Reset(t)
	logs := &bufferSincronizado{}

	// NewLoggerTo e o logger de producao com o redator no caminho, so escrevendo
	// no buffer: a varredura de log nao valeria nada contra um logger cru.
	log := platform.NewLoggerTo(logs, zerolog.DebugLevel)

	router, err := newRouter(configDeTeste(t), log, db, t.Context())
	require.NoError(t, err, "montar o router")

	return &app{router: router, db: db, logs: logs}
}

// configDeTeste monta uma Config valida sem passar pelo ambiente.
//
// Rate limits altos de proposito: os testes fazem varias chamadas de auth em
// sequencia, e o limite de producao (20/15m) transformaria a suite em 429.
func configDeTeste(t *testing.T) platform.Config {
	t.Helper()
	return platform.Config{
		Env:                   "test",
		LogLevel:              "debug",
		LogFormat:             "json",
		SessionSecret:         strings.Repeat("s", 64),
		SessionTTL:            30 * time.Minute,
		SessionAbsoluteTTL:    12 * time.Hour,
		PasswordPepper:        strings.Repeat("p", 64),
		CookieSecure:          false,
		CookieSameSite:        "Strict",
		PublicBaseURL:         "http://localhost:8080",
		CORSAllowedOrigins:    []string{"http://localhost:5173"},
		TrustedProxies:        []netip.Prefix{},
		MaxJSONBodyBytes:      1 << 20,
		MaxUploadBytes:        5 << 20,
		UploadDir:             t.TempDir(),
		RateLimitAuth:         platform.RateLimit{Count: 10_000, Window: time.Minute},
		RateLimitGlobal:       platform.RateLimit{Count: 100_000, Window: time.Minute},
		AllowOpenRegistration: true,
	}
}

// ---------------------------------------------------------------- requisicoes

type resposta struct {
	status int
	body   []byte
	header http.Header
}

func (r resposta) json(t *testing.T) map[string]any {
	t.Helper()
	var out map[string]any
	require.NoError(t, json.Unmarshal(r.body, &out), "corpo nao e JSON: %s", r.body)
	return out
}

func (a *app) do(t *testing.T, method, path, cookie string, body any) resposta {
	t.Helper()

	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}

	req := httptest.NewRequestWithContext(t.Context(), method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: cookie})
	}

	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)

	return resposta{status: rec.Code, body: rec.Body.Bytes(), header: rec.Header()}
}

// criaUsuario registra pela API e ajusta a role no banco.
//
// Passa pelo registro real de proposito: e o caminho que roda o Argon2 e grava o
// hash no formato que o login vai conferir. Inserir usuario na mao com hash falso
// faria o login falhar por motivo errado.
//
// O auto-registro nasce viewer (§ AuthService.Register), entao qualquer outra role
// precisa do UPDATE.
func (a *app) criaUsuario(t *testing.T, email string, role authz.Role) {
	t.Helper()

	reg := a.do(t, http.MethodPost, "/api/auth/register", "", map[string]any{
		"name": "Usuario " + string(role), "email": email, "password": senhaDeTeste,
	})
	require.Equal(t, http.StatusCreated, reg.status, "registro falhou: %s", reg.body)

	if role != authz.RoleViewer {
		require.NoError(t, a.db.Exec(
			`UPDATE users SET role = ? WHERE email = ?`, string(role), email,
		).Error)
	}
}

// criaSessao cria o usuario e ja devolve o token do cookie.
func (a *app) criaSessao(t *testing.T, email string, role authz.Role) string {
	t.Helper()
	a.criaUsuario(t, email, role)
	return a.login(t, email, senhaDeTeste)
}

func (a *app) login(t *testing.T, email, senha string) string {
	t.Helper()

	res := a.do(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"email": email, "password": senha,
	})
	require.Equal(t, http.StatusOK, res.status, "login falhou: %s", res.body)

	for _, c := range (&http.Response{Header: res.header}).Cookies() {
		if c.Name == middleware.SessionCookieName && c.Value != "" {
			return c.Value
		}
	}
	t.Fatalf("login 200 sem cookie de sessao; headers: %v", res.header)
	return ""
}

// ---------------------------------------------------------------- teste 1

// Teste 1 dos oito: **toda** rota que exige sessao responde 401 sem cookie, e a
// lista de rotas e gerada a partir da tabela.
//
// Escrito a mao, este teste cobre as rotas que alguem lembrou de listar. Gerado
// da tabela, ele cobre a rota nova que foi acrescentada no grupo errado — que e o
// erro que acontece de verdade e que code review deixa passar.
func TestIntegracao_TodaRotaProtegidaSemCookieDa401(t *testing.T) {
	a := novoApp(t)

	protegidas := 0

	for _, rt := range tabela(t) {
		if rt.auth != authSession {
			continue
		}
		protegidas++

		path := preencheParametros(rt.pattern)
		t.Run(rt.method+" "+rt.pattern, func(t *testing.T) {
			res := a.do(t, rt.method, path, "", corpoMinimo(rt.method))

			require.Equal(t, http.StatusUnauthorized, res.status,
				"%s %s devia responder 401 sem cookie e respondeu %d: %s",
				rt.method, rt.pattern, res.status, res.body)

			corpo := res.json(t)
			assert.Equal(t, "unauthorized", corpo["error"],
				"o codigo de erro tem que ser unauthorized")
			assert.NotEmpty(t, corpo["request_id"], "toda resposta de erro carrega request_id")
		})
	}

	require.Greater(t, protegidas, 15,
		"a varredura encontrou so %d rotas protegidas: a tabela mudou de forma", protegidas)
}

// Cookie invalido nao pode ser tratado como ausencia de cookie por acidente: os
// dois tem que dar 401, e nenhum dos dois pode virar 500.
func TestIntegracao_CookieInvalidoDa401(t *testing.T) {
	a := novoApp(t)

	for nome, token := range map[string]string{
		"token inexistente": uuid.NewString(),
		"token vazio":       "",
		"lixo":              "nao-e-um-token",
	} {
		t.Run(nome, func(t *testing.T) {
			res := a.do(t, http.MethodGet, "/api/auth/me", token, nil)
			assert.Equal(t, http.StatusUnauthorized, res.status, "corpo: %s", res.body)
		})
	}
}

// ---------------------------------------------------------------- teste 2

// Teste 2 dos oito: viewer em rota de escrita responde 403.
//
// Tambem gerado da tabela: cobre as rotas de dominio (stores, equipment,
// products, planograms), que antes desta fase so tinham teste de 403 nas de
// usuario e de arquivo.
func TestIntegracao_ViewerEmRotaDeEscritaDa403(t *testing.T) {
	a := novoApp(t)
	cookie := a.criaSessao(t, "viewer@example.com", authz.RoleViewer)

	testadas := 0

	for _, rt := range tabela(t) {
		// Rota de escrita = metodo mutante com permissao declarada. Filtrar pelo
		// sufixo ":write" da perm deixaria de fora POST/PATCH /api/users, que usam
		// user:manage e tambem tem que recusar viewer.
		if rt.auth != authSession || rt.perm == "" || !mutante(rt.method) {
			continue
		}
		testadas++

		path := preencheParametros(rt.pattern)
		t.Run(rt.method+" "+rt.pattern, func(t *testing.T) {
			res := a.do(t, rt.method, path, cookie, corpoMinimo(rt.method))

			require.Equal(t, http.StatusForbidden, res.status,
				"%s %s com viewer devia dar 403 e deu %d: %s",
				rt.method, rt.pattern, res.status, res.body)

			corpo := res.json(t)
			assert.Equal(t, "forbidden", corpo["error"])
		})
	}

	require.Greater(t, testadas, 8,
		"so %d rotas de escrita encontradas na tabela", testadas)
}

// O editor consegue escrever no mesmo caminho em que o viewer levou 403. Sem
// este par, um 403 vindo de qualquer outro motivo (rota errada, corpo invalido)
// passaria por controle de acesso funcionando.
func TestIntegracao_EditorEscreveOndeViewerFoiRecusado(t *testing.T) {
	a := novoApp(t)

	viewer := a.criaSessao(t, "viewer.par@example.com", authz.RoleViewer)
	editor := a.criaSessao(t, "editor.par@example.com", authz.RoleEditor)

	corpo := map[string]any{"name": "Loja do par"}

	recusado := a.do(t, http.MethodPost, "/api/stores", viewer, corpo)
	require.Equal(t, http.StatusForbidden, recusado.status, "corpo: %s", recusado.body)

	aceito := a.do(t, http.MethodPost, "/api/stores", editor, corpo)
	require.Equal(t, http.StatusCreated, aceito.status, "corpo: %s", aceito.body)
}

// ---------------------------------------------------------------- teste 3

// Teste 3 dos oito: recurso de loja fora do escopo responde **404**, nao 403 e
// nao 200.
//
// 403 seria pior que 404: confirmaria que o recurso existe para quem nao pode
// ve-lo, o que e vazamento de informacao por status code.
func TestIntegracao_LojaForaDoEscopoDa404(t *testing.T) {
	a := novoApp(t)

	admin := a.criaSessao(t, "admin.escopo@example.com", authz.RoleAdmin)

	minha := a.criaLoja(t, admin, "Loja do escopo")
	outra := a.criaLoja(t, admin, "Loja de fora")

	// Cria o editor, restringe o escopo e **so depois** loga: o middleware de
	// sessao carrega StoreIDs no login, entao restringir com a sessao ja aberta
	// deixaria o ator com escopo total ate o proximo login.
	const editor = "editor.escopo@example.com"
	a.criaUsuario(t, editor, authz.RoleEditor)
	a.restringeEscopo(t, editor, minha)
	restrito := a.login(t, editor, senhaDeTeste)

	dentro := a.do(t, http.MethodGet, "/api/stores/"+minha, restrito, nil)
	assert.Equal(t, http.StatusOK, dentro.status, "a loja do escopo tem que ser legivel: %s", dentro.body)

	fora := a.do(t, http.MethodGet, "/api/stores/"+outra, restrito, nil)
	require.Equal(t, http.StatusNotFound, fora.status,
		"fora do escopo tem que dar 404 (e nao 403, que confirmaria a existencia): %s", fora.body)
	assert.Equal(t, "not_found", fora.json(t)["error"])

	// PATCH e DELETE fora do escopo tambem sao 404, nao 403.
	patch := a.do(t, http.MethodPatch, "/api/stores/"+outra, restrito, map[string]any{"city": "X"})
	assert.Equal(t, http.StatusNotFound, patch.status, "corpo: %s", patch.body)

	del := a.do(t, http.MethodDelete, "/api/stores/"+outra, restrito, nil)
	assert.Equal(t, http.StatusNotFound, del.status, "corpo: %s", del.body)

	lista := a.do(t, http.MethodGet, "/api/stores", restrito, nil)
	require.Equal(t, http.StatusOK, lista.status)
	var lojas []map[string]any
	require.NoError(t, json.Unmarshal(lista.body, &lojas))
	assert.Len(t, lojas, 1, "a listagem so pode trazer a loja do escopo")
}

// ---------------------------------------------------------------- teste 5

// Teste 5 dos oito: `order` fora da whitelist responde 400 **e nao chega ao
// SQL**.
//
// A segunda metade e a que importa: nao existe forma de parametrizar ORDER BY em
// SQL, entao a whitelist e a unica defesa. O teste manda um order que seria
// destrutivo se concatenado e confere depois que a tabela continua inteira.
func TestIntegracao_OrderForaDaWhitelistDa400ENaoChegaAoSQL(t *testing.T) {
	a := novoApp(t)
	cookie := a.criaSessao(t, "admin.order@example.com", authz.RoleAdmin)

	a.criaLoja(t, cookie, "Loja que tem que sobreviver")
	antes := a.contaLojas(t)
	require.EqualValues(t, 1, antes)

	maliciosos := []string{
		"id; DROP TABLE stores",
		"(SELECT 1)",
		"password_hash",
		"stores.name",
		"name--",
	}

	for _, order := range maliciosos {
		t.Run(order, func(t *testing.T) {
			res := a.do(t, http.MethodGet, "/api/stores?order="+url.QueryEscape(order), cookie, nil)

			require.Equal(t, http.StatusBadRequest, res.status,
				"order=%q devia dar 400 e deu %d: %s", order, res.status, res.body)
			assert.Equal(t, "validation_error", res.json(t)["error"])
		})
	}

	// A prova de que nada chegou ao banco: a tabela existe e o conteudo esta
	// intacto. Se o `DROP TABLE` tivesse sido concatenado, esta contagem falharia
	// com erro de relacao inexistente.
	depois := a.contaLojas(t)
	assert.EqualValues(t, antes, depois, "a tabela stores tem que estar intacta")

	// E o caminho valido continua funcionando — senao o 400 acima poderia ser
	// "o parser recusa tudo".
	ok := a.do(t, http.MethodGet, "/api/stores?order=-name", cookie, nil)
	assert.Equal(t, http.StatusOK, ok.status, "corpo: %s", ok.body)
}

// ---------------------------------------------------------------- teste 7

// Teste 7 dos oito: DELETE de loja em uso responde 409 **com a contagem**.
//
// A contagem e o que torna o erro acionavel: "em uso" sem numero nao diz ao
// usuario o tamanho do problema.
func TestIntegracao_DeleteDeLojaEmUsoDa409ComContagem(t *testing.T) {
	a := novoApp(t)
	cookie := a.criaSessao(t, "admin.delete@example.com", authz.RoleAdmin)

	loja := a.criaLoja(t, cookie, "Loja em uso")
	lojaID := uuid.MustParse(loja)

	criaPlanogramaNoBanco(t, a.db, "Planograma 1", lojaID)
	criaPlanogramaNoBanco(t, a.db, "Planograma 2", lojaID)
	criaPlanogramaNoBanco(t, a.db, "Planograma 3", lojaID)

	res := a.do(t, http.MethodDelete, "/api/stores/"+loja, cookie, nil)
	require.Equal(t, http.StatusConflict, res.status, "corpo: %s", res.body)

	corpo := res.json(t)
	assert.Equal(t, "conflict", corpo["error"])

	details, ok := corpo["details"].([]any)
	require.True(t, ok, "o 409 tem que trazer details com a contagem: %s", res.body)
	require.NotEmpty(t, details)

	texto := string(res.body)
	assert.Contains(t, texto, "planograms", "o details tem que dizer qual dependencia bloqueou")
	assert.Contains(t, texto, "3", "o details tem que trazer a contagem (3 planogramas)")

	// A loja continua viva: um 409 que apaga metade seria pior que o erro.
	ainda := a.do(t, http.MethodGet, "/api/stores/"+loja, cookie, nil)
	assert.Equal(t, http.StatusOK, ainda.status)

	// Sem dependencia, o mesmo DELETE passa.
	livre := a.criaLoja(t, cookie, "Loja livre")
	semUso := a.do(t, http.MethodDelete, "/api/stores/"+livre, cookie, nil)
	assert.Equal(t, http.StatusNoContent, semUso.status, "corpo: %s", semUso.body)
}

// ---------------------------------------------------------------- varredura de log

// Critério da F9: um teste que varre a saida do logger e falha se senha, token ou
// cookie aparecerem.
//
// Roda o fluxo que de fato carrega segredo — registro, login, troca de senha,
// requisicao autenticada, login errado — e depois procura os valores literais no
// log. Testar o redator isoladamente (o que os unitarios ja fazem) nao prova que
// nenhum caminho da aplicacao escreve o valor antes de passar por ele.
func TestIntegracao_LogNaoVazaSenhaTokenNemCookie(t *testing.T) {
	a := novoApp(t)

	const (
		email       = "vazamento@example.com"
		senha       = "SenhaSecretaDoTeste123"
		senhaNova   = "OutraSenhaSecreta456"
		senhaErrada = "SenhaErradaDeProposito789"
	)

	reg := a.do(t, http.MethodPost, "/api/auth/register", "", map[string]any{
		"name": "Quem Vaza", "email": email, "password": senha,
	})
	require.Equal(t, http.StatusCreated, reg.status, "corpo: %s", reg.body)

	cookie := a.login(t, email, senha)

	a.do(t, http.MethodGet, "/api/auth/me", cookie, nil)
	a.do(t, http.MethodPost, "/api/auth/change-password", cookie, map[string]any{
		"current_password": senha, "new_password": senhaNova,
	})
	a.do(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"email": email, "password": senhaErrada,
	})
	a.do(t, http.MethodGet, "/api/users", cookie, nil)

	saida := a.logs.String()
	require.NotEmpty(t, saida, "o teste nao vale nada se o logger nao escreveu nada")

	proibidos := map[string]string{
		"a senha do registro":      senha,
		"a senha nova":             senhaNova,
		"a senha errada":           senhaErrada,
		"o token do cookie":        cookie,
		"o hash do argon2":         "$argon2id$",
		"o pepper da configuracao": strings.Repeat("p", 64),
		"o secret de sessao":       strings.Repeat("s", 64),
	}
	for oque, valor := range proibidos {
		assert.NotContains(t, saida, valor, "%s apareceu no log", oque)
	}

	// Os nomes de campo sensiveis tambem nao podem sair com valor: o redator
	// substitui por [REDACTED], entao a chave pode aparecer, o valor nao.
	for _, linha := range strings.Split(strings.TrimSpace(saida), "\n") {
		if linha == "" {
			continue
		}
		var registro map[string]any
		require.NoError(t, json.Unmarshal([]byte(linha), &registro),
			"toda linha de log tem que ser JSON valido: %s", linha)
		assertSemSegredo(t, registro, linha)
	}
}

// assertSemSegredo desce recursivamente e falha se um campo sensivel tiver valor
// que nao seja o marcador de redacao.
func assertSemSegredo(t *testing.T, no any, linha string) {
	t.Helper()

	sensiveis := []string{"password", "token", "secret", "pepper", "cookie", "authorization", "credential"}

	switch v := no.(type) {
	case map[string]any:
		for chave, valor := range v {
			baixa := strings.ToLower(chave)
			for _, s := range sensiveis {
				if strings.Contains(baixa, s) {
					assert.Equal(t, "[REDACTED]", valor,
						"o campo %q saiu com valor no log: %s", chave, linha)
				}
			}
			assertSemSegredo(t, valor, linha)
		}
	case []any:
		for _, item := range v {
			assertSemSegredo(t, item, linha)
		}
	}
}

// ---------------------------------------------------------------- helpers

// mutante diz se o metodo escreve.
func mutante(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete:
		return true
	default:
		return false
	}
}

func (a *app) criaLoja(t *testing.T, cookie, nome string) string {
	t.Helper()
	res := a.do(t, http.MethodPost, "/api/stores", cookie, map[string]any{"name": nome})
	require.Equal(t, http.StatusCreated, res.status, "criar loja: %s", res.body)

	id, ok := res.json(t)["id"].(string)
	require.True(t, ok, "resposta sem id: %s", res.body)
	return id
}

func (a *app) restringeEscopo(t *testing.T, email, storeID string) {
	t.Helper()
	var userID uuid.UUID
	require.NoError(t, a.db.Raw(`SELECT id FROM users WHERE email = ?`, email).Row().Scan(&userID))

	require.NoError(t, a.db.Exec(
		`UPDATE users SET scope_all_stores = false WHERE id = ?`, userID).Error)
	require.NoError(t, a.db.Exec(
		`INSERT INTO user_stores (user_id, store_id) VALUES (?, ?)`, userID, storeID).Error)
}

func (a *app) contaLojas(t *testing.T) int64 {
	t.Helper()
	var n int64
	require.NoError(t, a.db.Raw(`SELECT count(*) FROM stores WHERE deleted_at IS NULL`).Scan(&n).Error)
	return n
}

// criaPlanogramaNoBanco insere direto: o teste quer a dependencia existindo, nao
// exercitar o endpoint de planograma. equipment_id e NOT NULL, entao vem junto.
func criaPlanogramaNoBanco(t *testing.T, db *gorm.DB, nome string, storeID uuid.UUID) {
	t.Helper()

	var equipamento uuid.UUID
	require.NoError(t, db.Raw(`
		INSERT INTO equipment (name, equipment_type, height, width, num_shelves)
		VALUES (?, 'Gondola', 200.00, 120.00, 4) RETURNING id
	`, "Equipamento de "+nome).Row().Scan(&equipamento))

	require.NoError(t, db.Exec(`
		INSERT INTO planograms (name, store_id, equipment_id, layout_data)
		VALUES (?, ?, ?, '{}'::jsonb)
	`, nome, storeID, equipamento).Error)
}

// preencheParametros troca {id} por um uuid valido, para o teste medir
// autenticacao e nao erro de parsing de rota.
func preencheParametros(pattern string) string {
	return strings.ReplaceAll(pattern, "{id}", uuid.NewString())
}

// corpoMinimo devolve um corpo JSON vazio para os metodos que exigem corpo.
//
// `{}` e nao um corpo valido de proposito: o teste quer que a rota pare em 401 ou
// 403 **antes** de validar campo. Se a validacao viesse primeiro, um 400
// esconderia a falta de checagem de sessao.
func corpoMinimo(method string) any {
	switch method {
	case http.MethodPost, http.MethodPatch, http.MethodPut:
		return map[string]any{}
	default:
		return nil
	}
}
