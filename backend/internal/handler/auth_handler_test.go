package handler_test

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/handler"
	"planograma/backend/internal/middleware"
	"planograma/backend/internal/platform"
	"planograma/backend/internal/service"
	"planograma/backend/internal/storage"
	"planograma/backend/internal/testsupport"
)

const validPassword = "senha_com_12_ou_mais"

// api monta a pilha HTTP completa da F2 sobre repositories in-memory, para os
// testes exercitarem o mesmo caminho que o `curl` percorre.
type api struct {
	router     http.Handler
	users      *testsupport.UserRepo
	sessions   *testsupport.SessionRepo
	userStores *testsupport.UserStoreRepo
	hasher     *crypto.Hasher
	logs       *strings.Builder
	probe      *actorProbe

	fileRepo  *testsupport.FileRepo
	fileStore *storage.FS
	plano     planogramDeps
}

// planogramDeps sao os dubles que o teste de planograma usa para controlar escopo de
// loja e de equipamento.
type planogramDeps struct {
	repo      *testsupport.ResourceRepo[entity.Planogram]
	stores    *testsupport.ResourceRepo[entity.Store]
	equipment *testsupport.ResourceRepo[entity.Equipment]
}

// storageKeys lista as chaves gravadas em disco, relativas a raiz. Usa o storage de
// verdade (num t.TempDir()), nao um dublê: e o que exercita a geracao de chave e a
// escrita atomica.
func (a *api) storageKeys(t *testing.T) []string {
	t.Helper()

	var keys []string
	err := filepath.WalkDir(a.fileStore.Root(), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(a.fileStore.Root(), path)
		if relErr != nil {
			return relErr
		}
		keys = append(keys, filepath.ToSlash(rel))
		return nil
	})
	require.NoError(t, err)
	return keys
}

// storedFiles devolve o metadado dos arquivos nao apagados.
func (a *api) storedFiles(t *testing.T) []entity.File {
	t.Helper()
	return a.fileRepo.Live()
}

// actorProbe e um handler protegido que so guarda o ator que o middleware de
// sessao injetou. E o jeito de inspecionar o ator **atravessando a pilha real**,
// em vez de construir um a mao no teste e nao exercitar o middleware.
type actorProbe struct {
	mu    sync.Mutex
	actor *authz.Actor
}

func (p *actorProbe) handle(w http.ResponseWriter, r *http.Request) {
	a, ok := authz.ActorFrom(r.Context())

	p.mu.Lock()
	defer p.mu.Unlock()
	if ok {
		p.actor = &a
	} else {
		p.actor = nil
	}
	w.WriteHeader(http.StatusNoContent)
}

func (p *actorProbe) get() *authz.Actor {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.actor
}

// actorFor faz uma requisicao autenticada e devolve o ator que o middleware
// montou para ela.
func (a *api) actorFor(t *testing.T, cookie *http.Cookie) *authz.Actor {
	t.Helper()
	rec := a.do(t, http.MethodGet, "/api/_probe/actor", "", cookie)
	require.Equal(t, http.StatusNoContent, rec.Code)
	return a.probe.get()
}

// putUser insere um usuario ativo direto no repositorio, sem passar pelo
// /register — util quando o teste precisa de uma conta cujo orcamento de rate
// limit por e-mail ainda esta intacto.
func (a *api) putUser(t *testing.T, email, password string) uuid.UUID {
	t.Helper()

	hash, err := a.hasher.Hash(password)
	require.NoError(t, err)

	id := uuid.New()
	a.users.Put(entity.User{
		ID: id, Name: "Usuario de Teste", Email: service.NormalizeEmail(email),
		PasswordHash: hash, Role: authz.RoleViewer, ScopeAllStores: true,
		Status: entity.UserStatusActive, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	})
	return id
}

type apiOptions struct {
	authLimit platform.RateLimit
	// uploadBytes sobrescreve MAX_UPLOAD_BYTES. 0 = 5 MB.
	uploadBytes int64
}

func newAPI(t *testing.T, opts apiOptions) *api {
	t.Helper()

	if opts.authLimit.Count == 0 {
		opts.authLimit = platform.RateLimit{Count: 1000, Window: time.Minute}
	}
	if opts.uploadBytes == 0 {
		opts.uploadBytes = 5 << 20
	}

	hasher, err := crypto.NewHasher("pepper-de-teste-com-mais-de-32-bytes")
	require.NoError(t, err)

	users := testsupport.NewUserRepo()
	sessions := testsupport.NewSessionRepo(users)
	userStores := testsupport.NewUserStoreRepo()

	logs := &strings.Builder{}
	log := platform.NewLoggerTo(logs, zerolog.DebugLevel)

	authService := service.NewAuthService(users, sessions, hasher, log, service.AuthOptions{
		SessionTTL:         168 * time.Hour,
		SessionAbsoluteTTL: 720 * time.Hour,
	})

	userService := service.NewUserService(users, userStores, hasher, log)

	planoRepo := testsupport.NewResourceRepo[entity.Planogram](entity.PlanogramSpec)
	planoStores := testsupport.NewResourceRepo[entity.Store](entity.StoreSpec)
	planoEquip := testsupport.NewResourceRepo[entity.Equipment](entity.EquipmentSpec)
	planoRepo.Hydrate = func(id uuid.UUID, changes entity.Changes) entity.Planogram {
		p := entity.Planogram{ID: id, Version: 1}
		if v, ok := changes["name"].(string); ok {
			p.Name = v
		}
		if v, ok := changes["store_id"].(uuid.UUID); ok {
			p.StoreID = v
		}
		if v, ok := changes["layout_data"].(entity.JSONObject); ok {
			p.LayoutData = v
		}
		return p
	}
	planogramService := service.NewPlanogramService(planoRepo, planoStores, planoEquip, log)
	planogramHandler := handler.NewResourceHandler(planogramService)

	fileRepo := testsupport.NewFileRepo()
	fileStore, err := storage.NewFS(t.TempDir())
	require.NoError(t, err)
	fileService := service.NewFileService(fileRepo, fileStore, "http://api.test", log, nil)

	authLimiter := middleware.NewLimiter(opts.authLimit, nil)
	authHandler := handler.NewAuthHandler(authService, authLimiter, false, nil)
	userHandler := handler.NewUserHandler(userService, authLimiter)
	fileHandler := handler.NewFileHandler(fileService, opts.uploadBytes)
	probe := &actorProbe{}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP(nil))
	r.Use(middleware.Logger(log))
	r.Use(middleware.Recovery)
	r.Use(middleware.SecurityHeaders)

	r.Route("/api", func(apiRouter chi.Router) {
		apiRouter.Group(func(pub chi.Router) {
			pub.Use(middleware.RateLimit(authLimiter, "auth"))
			pub.Post("/auth/register", authHandler.Register)
			pub.Post("/auth/login", authHandler.Login)
		})
		apiRouter.Group(func(priv chi.Router) {
			priv.Use(middleware.Session(sessions, userStores, middleware.SessionOptions{
				TTL: 168 * time.Hour, CookieSecure: false,
			}))
			// BodyLimit por rota, como no cmd/api: o upload precisa de um limite maior
			// que o de JSON.
			priv.Use(middleware.BodyLimit(1 << 20))
			priv.Post("/auth/logout", authHandler.Logout)
			priv.Get("/auth/me", authHandler.Me)
			priv.Post("/auth/change-password", authHandler.ChangePassword)
			priv.Get("/_probe/actor", probe.handle)

			// Mesma cadeia do cmd/api: RequirePerm depois da sessao.
			priv.With(middleware.RequirePerm(authz.UserManage)).
				Get("/users", userHandler.List)
			priv.With(middleware.RequirePerm(authz.UserManage)).
				Post("/users", userHandler.Create)
			priv.With(middleware.RequirePerm(authz.UserManage)).
				Patch("/users/{id}", userHandler.Patch)

			priv.With(middleware.BodyLimit(opts.uploadBytes), middleware.RequirePerm(authz.FileWrite)).
				Post("/files", fileHandler.Create)
			priv.Get("/files/{id}", fileHandler.Get)
			priv.With(middleware.RequirePerm(authz.FileWrite)).
				Delete("/files/{id}", fileHandler.Delete)

			priv.With(middleware.RequirePerm(authz.PlanoRead)).Get("/planograms", planogramHandler.List)
			priv.With(middleware.RequirePerm(authz.PlanoRead)).Get("/planograms/{id}", planogramHandler.Get)
			priv.With(middleware.RequirePerm(authz.PlanoWrite)).Post("/planograms", planogramHandler.Create)
			priv.With(middleware.RequirePerm(authz.PlanoWrite)).Patch("/planograms/{id}", planogramHandler.Patch)
			priv.With(middleware.RequirePerm(authz.PlanoWrite)).Delete("/planograms/{id}", planogramHandler.Delete)
		})
	})

	return &api{
		router: r, users: users, sessions: sessions, userStores: userStores,
		hasher: hasher, logs: logs, probe: probe,
		fileRepo: fileRepo, fileStore: fileStore,
		plano: planogramDeps{repo: planoRepo, stores: planoStores, equipment: planoEquip},
	}
}

// do faz uma requisicao. cookies e opcional.
func (a *api) do(t *testing.T, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, path, reader)
	req.RemoteAddr = "203.0.113.10:12345"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}

	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() { //nolint:bodyclose // ResponseRecorder nao abre corpo
		if c.Name == middleware.SessionCookieName {
			return c
		}
	}
	return nil
}

// registerAna registra um usuario e devolve o cookie de sessao.
func (a *api) registerAna(t *testing.T) *http.Cookie {
	t.Helper()
	rec := a.do(t, http.MethodPost, "/api/auth/register",
		`{"name":"Ana Silva","email":"ana@example.com","password":"`+validPassword+`"}`)
	require.Equal(t, http.StatusCreated, rec.Code, "corpo: %s", rec.Body.String())

	cookie := sessionCookie(t, rec)
	require.NotNil(t, cookie)
	return cookie
}

// Criterio de aceite: register -> 201 e cookie.
func TestRegister_201ComCookie(t *testing.T) {
	a := newAPI(t, apiOptions{})

	rec := a.do(t, http.MethodPost, "/api/auth/register",
		`{"name":"Ana Silva","email":"  Ana@Example.COM ","password":"`+validPassword+`"}`)

	require.Equal(t, http.StatusCreated, rec.Code, "corpo: %s", rec.Body.String())

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "Ana Silva", body["name"])
	assert.Equal(t, "ana@example.com", body["email"], "e-mail normalizado na resposta")
	assert.Equal(t, "viewer", body["role"])
	assert.Equal(t, true, body["scope_all_stores"])
	assert.NotEmpty(t, body["id"])
	assert.NotEmpty(t, body["created_date"])

	// O hash da senha nunca sai na resposta, em campo nenhum.
	assert.NotContains(t, body, "password_hash")
	assert.NotContains(t, body, "password")
	assert.NotContains(t, rec.Body.String(), "argon2")

	cookie := sessionCookie(t, rec)
	require.NotNil(t, cookie, "o registro tem que abrir sessao")
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
	assert.NotEmpty(t, cookie.Value)
}

// Criterio de aceite: com o cookie, /auth/me responde 200.
func TestMe_ComCookie200(t *testing.T) {
	a := newAPI(t, apiOptions{})
	cookie := a.registerAna(t)

	rec := a.do(t, http.MethodGet, "/api/auth/me", "", cookie)

	require.Equal(t, http.StatusOK, rec.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "ana@example.com", body["email"])
	assert.Equal(t, "viewer", body["role"])
	assert.NotContains(t, rec.Body.String(), "argon2")

	// O contrato do /auth/me e exatamente estes seis campos.
	assert.ElementsMatch(t,
		[]string{"id", "name", "email", "role", "scope_all_stores", "created_date"},
		keysOf(body))
}

// Criterio de aceite: sem cookie, 401.
func TestRotasProtegidas_SemCookie401(t *testing.T) {
	a := newAPI(t, apiOptions{})

	protegidas := []struct {
		method, path, body string
	}{
		{http.MethodGet, "/api/auth/me", ""},
		{http.MethodPost, "/api/auth/logout", ""},
		{http.MethodPost, "/api/auth/change-password", `{"current_password":"a","new_password":"b"}`},
	}

	for _, rota := range protegidas {
		t.Run(rota.method+" "+rota.path, func(t *testing.T) {
			rec := a.do(t, rota.method, rota.path, rota.body)
			assert.Equal(t, http.StatusUnauthorized, rec.Code)

			var body platform.ErrorBody
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, "unauthorized", body.Error)
		})
	}
}

func TestRotasProtegidas_CookieInvalido401(t *testing.T) {
	a := newAPI(t, apiOptions{})
	a.registerAna(t)

	rec := a.do(t, http.MethodGet, "/api/auth/me", "",
		&http.Cookie{Name: middleware.SessionCookieName, Value: "token-inventado"})

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

// Criterio de aceite: senha errada e e-mail inexistente tem que dar respostas
// indistinguiveis.
//
// Duas ressalvas sobre "byte a byte", que nao e possivel ao pe da letra:
//
//  1. o corpo carrega o request_id, unico por requisicao;
//  2. `Date` e `X-RateLimit-Reset` derivam do relogio, e as duas chamadas nao
//     acontecem no mesmo instante (cada uma roda um Argon2 de ~100 ms).
//
// Nenhum dos tres diz nada sobre a conta. A comparacao normaliza o request_id,
// ignora os dois headers de relogio, e exige igualdade em todo o resto —
// incluindo `X-RateLimit-Limit` e `X-RateLimit-Remaining`, que sao comparados
// explicitamente porque *esses* poderiam vazar a diferenca.
//
// Os dois e-mails sao novos para o rate limit (o usuario existente e inserido
// direto no repositorio, sem passar pelo /register), senao a comparacao mediria
// o orcamento gasto antes do teste em vez da propriedade que interessa.
func TestLogin_RespostasIndistinguiveis(t *testing.T) {
	a := newAPI(t, apiOptions{})
	a.putUser(t, "existente@example.com", validPassword)

	inicioSenhaErrada := time.Now()
	senhaErrada := a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"existente@example.com","password":"senha_errada_mesmo"}`)
	duracaoSenhaErrada := time.Since(inicioSenhaErrada)

	inicioInexistente := time.Now()
	emailInexistente := a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"inexistente@example.com","password":"`+validPassword+`"}`)
	duracaoInexistente := time.Since(inicioInexistente)

	require.Equal(t, http.StatusUnauthorized, senhaErrada.Code)
	require.Equal(t, http.StatusUnauthorized, emailInexistente.Code)

	assert.Equal(t,
		normalizeRequestID(senhaErrada.Body.String()),
		normalizeRequestID(emailInexistente.Body.String()),
		"o corpo tem que ser identico fora do request_id")

	ignorados := []string{"X-Request-Id", "Date", "X-Ratelimit-Reset"}
	assert.Equal(t,
		headersWithout(senhaErrada, ignorados...),
		headersWithout(emailInexistente, ignorados...),
		"nenhum header pode diferenciar os dois casos")

	// Os contadores de rate limit tem que bater: se o caminho do e-mail
	// inexistente nao consumisse token, a diferenca revelaria que a conta nao
	// existe.
	assert.Equal(t,
		senhaErrada.Header().Get("X-RateLimit-Remaining"),
		emailInexistente.Header().Get("X-RateLimit-Remaining"))

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(senhaErrada.Body.Bytes(), &body))
	assert.Equal(t, service.CodeInvalidCredentials, body.Error)

	// A resposta nao pode revelar se o e-mail existe, nem por omissao de details.
	assert.Empty(t, body.Details)

	// Latencia equivalente: o e-mail inexistente roda um hash dummy com os mesmos
	// parametros. Sem ele, esse caminho voltaria em microssegundos e o tempo de
	// resposta entregaria quais contas existem. A margem e larga de proposito —
	// o objetivo e pegar a ausencia do hash dummy, nao medir performance.
	assert.Greater(t, duracaoInexistente*4, duracaoSenhaErrada,
		"o caminho do e-mail inexistente esta rapido demais: o hash dummy nao rodou (%v vs %v)",
		duracaoInexistente, duracaoSenhaErrada)
}

// Usuario desativado tambem cai no mesmo 401 generico.
func TestLogin_UsuarioDesativadoMesmoErro(t *testing.T) {
	a := newAPI(t, apiOptions{})
	a.registerAna(t)

	found, err := a.users.FindByEmail(t.Context(), "ana@example.com")
	require.NoError(t, err)
	found.Status = "disabled"
	a.users.Put(*found)

	rec := a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"ana@example.com","password":"`+validPassword+`"}`)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, service.CodeInvalidCredentials, body.Error)
	assert.NotContains(t, strings.ToLower(body.Message), "desativad",
		"nao dizer que a conta esta desativada: isso confirma que ela existe")
}

func TestLogin_SucessoAbreNovaSessao(t *testing.T) {
	a := newAPI(t, apiOptions{})
	a.registerAna(t)
	require.Equal(t, 1, a.sessions.Count())

	rec := a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"ANA@example.com","password":"`+validPassword+`"}`)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 2, a.sessions.Count(), "login em outro dispositivo nao derruba o primeiro")

	cookie := sessionCookie(t, rec)
	require.NotNil(t, cookie)
	rec = a.do(t, http.MethodGet, "/api/auth/me", "", cookie)
	assert.Equal(t, http.StatusOK, rec.Code)
}

// Criterio de aceite: a 21a tentativa de login no mesmo IP em 15 min -> 429 com
// Retry-After.
func TestLogin_RateLimitPorIP(t *testing.T) {
	a := newAPI(t, apiOptions{authLimit: platform.RateLimit{Count: 20, Window: 15 * time.Minute}})

	// E-mails diferentes a cada tentativa: assim o limite por credencial nao
	// interfere e o que barra e o limite por IP.
	for i := 1; i <= 20; i++ {
		rec := a.do(t, http.MethodPost, "/api/auth/login",
			`{"email":"tentativa`+strconv.Itoa(i)+`@example.com","password":"`+validPassword+`"}`)
		require.Equal(t, http.StatusUnauthorized, rec.Code, "tentativa %d deveria ser 401, nao 429", i)
	}

	rec := a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"tentativa21@example.com","password":"`+validPassword+`"}`)

	require.Equal(t, http.StatusTooManyRequests, rec.Code, "a 21a tentativa tem que ser barrada")

	retryAfter := rec.Header().Get("Retry-After")
	require.NotEmpty(t, retryAfter, "429 tem que trazer Retry-After")
	seconds, err := strconv.Atoi(retryAfter)
	require.NoError(t, err)
	assert.Positive(t, seconds)
	assert.Equal(t, "20", rec.Header().Get("X-RateLimit-Limit"))
	assert.Equal(t, "0", rec.Header().Get("X-RateLimit-Remaining"))
}

// O limite por credencial e o que trava password spraying: o atacante que troca
// de IP continua barrado na mesma conta.
func TestLogin_RateLimitPorCredencial(t *testing.T) {
	a := newAPI(t, apiOptions{authLimit: platform.RateLimit{Count: 5, Window: 15 * time.Minute}})

	var lastCode int
	for range 10 {
		rec := a.do(t, http.MethodPost, "/api/auth/login",
			`{"email":"alvo@example.com","password":"tentativa_de_senha"}`)
		lastCode = rec.Code
	}
	assert.Equal(t, http.StatusTooManyRequests, lastCode)

	// A mesma normalizacao do cadastro vale para a chave do limite: trocar a caixa
	// das letras nao ganha um orcamento novo.
	rec := a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"ALVO@EXAMPLE.COM","password":"tentativa_de_senha"}`)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}

func TestLogout(t *testing.T) {
	a := newAPI(t, apiOptions{})
	cookie := a.registerAna(t)
	require.Equal(t, 1, a.sessions.Count())

	rec := a.do(t, http.MethodPost, "/api/auth/logout", "", cookie)

	require.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, rec.Body.String(), "204 nao leva corpo")
	assert.Equal(t, 0, a.sessions.Count(), "a sessao sai do banco")

	cleared := sessionCookie(t, rec)
	require.NotNil(t, cleared)
	assert.Empty(t, cleared.Value)
	assert.Negative(t, cleared.MaxAge)

	// O cookie antigo nao vale mais.
	rec = a.do(t, http.MethodGet, "/api/auth/me", "", cookie)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestChangePassword(t *testing.T) {
	a := newAPI(t, apiOptions{})
	cookie := a.registerAna(t)

	// Abre uma segunda sessao, que deve cair na troca.
	rec := a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"ana@example.com","password":"`+validPassword+`"}`)
	require.Equal(t, http.StatusOK, rec.Code)
	outra := sessionCookie(t, rec)
	require.Equal(t, 2, a.sessions.Count())

	rec = a.do(t, http.MethodPost, "/api/auth/change-password",
		`{"current_password":"`+validPassword+`","new_password":"nova_senha_bem_longa"}`, cookie)
	require.Equal(t, http.StatusNoContent, rec.Code, "corpo: %s", rec.Body.String())

	// A sessao que fez a troca continua valendo; a outra cai.
	assert.Equal(t, http.StatusOK, a.do(t, http.MethodGet, "/api/auth/me", "", cookie).Code)
	assert.Equal(t, http.StatusUnauthorized, a.do(t, http.MethodGet, "/api/auth/me", "", outra).Code)

	// A senha nova vale, a antiga nao.
	assert.Equal(t, http.StatusOK, a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"ana@example.com","password":"nova_senha_bem_longa"}`).Code)
	assert.Equal(t, http.StatusUnauthorized, a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"ana@example.com","password":"`+validPassword+`"}`).Code)
}

// Senha atual errada tem que ser 400, nao 401: o interceptador global de 401 do
// frontend (F8/L3) deslogaria o usuario no meio da troca de senha.
func TestChangePassword_SenhaAtualErradaNaoDesloga(t *testing.T) {
	a := newAPI(t, apiOptions{})
	cookie := a.registerAna(t)

	rec := a.do(t, http.MethodPost, "/api/auth/change-password",
		`{"current_password":"senha_errada_1234","new_password":"nova_senha_bem_longa"}`, cookie)

	require.Equal(t, http.StatusBadRequest, rec.Code)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "invalid_current_password", body.Error)
	require.NotEmpty(t, body.Details)
	assert.Equal(t, "current_password", body.Details[0].Field)

	// A sessao continua valida.
	assert.Equal(t, http.StatusOK, a.do(t, http.MethodGet, "/api/auth/me", "", cookie).Code)
}

func TestRegister_EmailDuplicado409(t *testing.T) {
	a := newAPI(t, apiOptions{})
	a.registerAna(t)

	rec := a.do(t, http.MethodPost, "/api/auth/register",
		`{"name":"Outra Ana","email":"ANA@example.com","password":"`+validPassword+`"}`)

	require.Equal(t, http.StatusConflict, rec.Code)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "conflict", body.Error)
	require.NotEmpty(t, body.Details)
	assert.Equal(t, "email", body.Details[0].Field)
}

func TestRegister_SenhaCurta400ComDetails(t *testing.T) {
	a := newAPI(t, apiOptions{})

	rec := a.do(t, http.MethodPost, "/api/auth/register",
		`{"name":"Ana","email":"ana@example.com","password":"12345678"}`)

	require.Equal(t, http.StatusBadRequest, rec.Code)

	var body platform.ErrorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "validation_error", body.Error)
	require.NotEmpty(t, body.Details)
	assert.Equal(t, "password", body.Details[0].Field)
	assert.Contains(t, body.Details[0].Message, "12")
}

// O F2 exige que senha, token e cookie nunca apareçam no log. Aqui o fluxo
// inteiro roda e a saida e varrida.
func TestFluxoCompleto_NaoVazaSegredoNoLog(t *testing.T) {
	a := newAPI(t, apiOptions{})

	cookie := a.registerAna(t)
	a.do(t, http.MethodGet, "/api/auth/me", "", cookie)
	a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"ana@example.com","password":"`+validPassword+`"}`)
	a.do(t, http.MethodPost, "/api/auth/login",
		`{"email":"ana@example.com","password":"senha_errada_mesmo"}`)
	a.do(t, http.MethodPost, "/api/auth/change-password",
		`{"current_password":"`+validPassword+`","new_password":"nova_senha_bem_longa"}`, cookie)
	a.do(t, http.MethodPost, "/api/auth/logout", "", cookie)

	logs := a.logs.String()
	require.NotEmpty(t, logs, "o teste so vale se algo foi logado")

	proibidos := map[string]string{
		"senha de registro": validPassword,
		"senha nova":        "nova_senha_bem_longa",
		"senha errada":      "senha_errada_mesmo",
		"token de sessao":   cookie.Value,
		"hash da senha":     "$argon2id$",
	}
	for name, segredo := range proibidos {
		assert.NotContains(t, logs, segredo, "vazou no log: %s", name)
	}

	// O log continua util: request_id e rota estao lá.
	assert.Contains(t, logs, "/api/auth/login")
	assert.Contains(t, logs, "request_id")
}

func TestSecurityHeaders_EmTodaResposta(t *testing.T) {
	a := newAPI(t, apiOptions{})

	for _, rec := range []*httptest.ResponseRecorder{
		a.do(t, http.MethodGet, "/api/auth/me", ""),
		a.do(t, http.MethodPost, "/api/auth/register",
			`{"name":"Ana","email":"ana@example.com","password":"`+validPassword+`"}`),
	} {
		assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
		assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
		assert.NotEmpty(t, rec.Header().Get("Content-Security-Policy"))
	}
}

var requestIDPattern = regexp.MustCompile(`"request_id":"[^"]*"`)

func normalizeRequestID(body string) string {
	return requestIDPattern.ReplaceAllString(body, `"request_id":"<normalizado>"`)
}

func headersWithout(rec *httptest.ResponseRecorder, ignore ...string) map[string][]string {
	skip := make(map[string]struct{}, len(ignore))
	for _, name := range ignore {
		skip[http.CanonicalHeaderKey(name)] = struct{}{}
	}

	out := make(map[string][]string)
	for name, values := range rec.Header() {
		if _, ok := skip[http.CanonicalHeaderKey(name)]; ok {
			continue
		}
		out[name] = values
	}
	return out
}

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
