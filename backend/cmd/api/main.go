// Command api sobe o servidor HTTP do planograma.
//
// O wiring e explicito, sem framework de injecao de dependencia: le config,
// monta logger, abre o banco, registra rotas e serve.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
	"gorm.io/gorm"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/domain/entity"
	"planograma/backend/internal/domain/repository"
	"planograma/backend/internal/handler"
	"planograma/backend/internal/middleware"
	"planograma/backend/internal/platform"
	"planograma/backend/internal/repository/postgres"
	"planograma/backend/internal/service"
	"planograma/backend/internal/storage"
)

// Timeouts explicitos do servidor. Os defaults do net/http sao "sem limite", o
// que basta para uma conexao ociosa segurar um goroutine para sempre.
const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 120 * time.Second
	shutdownTimeout   = 15 * time.Second
	bootTimeout       = 30 * time.Second
)

// version e sobrescrevivel por -ldflags; o commit vem do build info do Go.
var version = "dev"

func main() {
	if err := run(); err != nil {
		// O logger pode nao existir ainda (erro de config), por isso stderr cru.
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := platform.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}

	log := platform.NewLogger(cfg)
	log.Info().
		Str("env", cfg.Env).
		Str("addr", cfg.Addr()).
		Str("log_format", cfg.LogFormat).
		Str("version", version).
		Msg("iniciando api do planograma")

	// Contexto cancelado no primeiro SIGINT/SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	bootCtx, cancelBoot := context.WithTimeout(ctx, bootTimeout)
	defer cancelBoot()

	db, err := platform.OpenDB(bootCtx, cfg, log)
	if err != nil {
		return err
	}
	defer func() {
		if err := platform.CloseDB(db); err != nil {
			log.Error().Err(err).Msg("falha ao fechar o pool do postgres")
		}
	}()

	router, err := newRouter(cfg, log, db, bootCtx)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           router,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	return serve(ctx, srv, log)
}

// newRouter monta a cadeia de middlewares e as rotas.
//
// Ordem importa: RequestID primeiro (o logger precisa do id), RealIP em seguida
// (logger e rate limit leem o IP resolvido), Logger depois — para registrar
// tambem os 500 gerados pelo Recovery —, e Recovery mais perto do handler.
func newRouter(cfg platform.Config, log zerolog.Logger, db *gorm.DB, bootCtx context.Context) (http.Handler, error) {
	hasher, err := crypto.NewHasher(cfg.PasswordPepper)
	if err != nil {
		return nil, fmt.Errorf("montar hasher de senha: %w", err)
	}

	users := postgres.NewUserRepository(db)
	sessions := postgres.NewSessionRepository(db)
	userStores := postgres.NewUserStoreRepository(db)

	authService := service.NewAuthService(users, sessions, hasher, log, service.AuthOptions{
		SessionTTL:         cfg.SessionTTL,
		SessionAbsoluteTTL: cfg.SessionAbsoluteTTL,
	})
	userService := service.NewUserService(users, userStores, hasher, log)

	fileStore, err := storage.NewFS(cfg.UploadDir)
	if err != nil {
		return nil, err
	}
	log.Info().Str("upload_dir", fileStore.Root()).Msg("storage de arquivos em disco")
	fileService := service.NewFileService(
		postgres.NewFileRepository(db), fileStore, cfg.PublicBaseURL, log, nil)

	storeRepo := postgres.NewResourceRepository[entity.Store](db, entity.StoreSpec)
	equipmentRepo := postgres.NewResourceRepository[entity.Equipment](db, entity.EquipmentSpec)

	storeService := service.NewStoreService(storeRepo, log)
	equipmentService := service.NewEquipmentService(equipmentRepo, log)
	productService := service.NewProductService(
		postgres.NewResourceRepository[entity.Product](db, entity.ProductSpec), log)
	// O planograma valida store_id/equipment_id contra o escopo do ator, entao precisa
	// dos repositories dos dois.
	planogramService := service.NewPlanogramService(
		postgres.NewResourceRepository[entity.Planogram](db, entity.PlanogramSpec),
		storeRepo, equipmentRepo, log)

	authLimiter := middleware.NewLimiter(cfg.RateLimitAuth, nil)
	globalLimiter := middleware.NewLimiter(cfg.RateLimitGlobal, nil)

	appHandlers := handlers{
		auth:       handler.NewAuthHandler(authService, authLimiter, cfg.CookieSecure, nil),
		users:      handler.NewUserHandler(userService, authLimiter),
		files:      handler.NewFileHandler(fileService, cfg.MaxUploadBytes),
		stores:     handler.NewResourceHandler(storeService),
		equipment:  handler.NewResourceHandler(equipmentService),
		products:   handler.NewResourceHandler(productService),
		planograms: handler.NewResourceHandler(planogramService),
		health: handler.NewHealthHandler(
			func(ctx context.Context) error { return platform.Ping(ctx, db) },
			buildInfo(),
		),
	}

	devAuto, err := devAutoLoginMiddleware(bootCtx, cfg, log, authService, sessions)
	if err != nil {
		return nil, err
	}

	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP(cfg.TrustedProxies))
	r.Use(middleware.Logger(log))
	r.Use(middleware.Recovery)
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.CORS(cfg.CORSAllowedOrigins))
	// BodyLimit nao e global: cada rota declara o seu na tabela, porque o upload
	// precisa de um limite maior que o de JSON.

	// Caminho inexistente responde JSON, como o resto da API. Sem isso o chi
	// devolve texto puro, e a omissao da rota de registro (quando
	// ALLOW_OPEN_REGISTRATION=false) seria distinguivel de um 404 comum.
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		platform.WriteError(w, req, derr.NotFound("recurso nao encontrado"))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		platform.WriteError(w, req, derr.NotFound("recurso nao encontrado"))
	})

	if !cfg.AllowOpenRegistration {
		log.Warn().Msg("ALLOW_OPEN_REGISTRATION=false: POST /api/auth/register nao esta registrada")
	}

	mount(r, routeTable(appHandlers, cfg.AllowOpenRegistration, cfg.MaxUploadBytes), routeDeps{
		globalLimiter: globalLimiter,
		authLimiter:   authLimiter,
		jsonBodyLimit: cfg.MaxJSONBodyBytes,
		devAutoLogin:  devAuto,
		requireSession: middleware.Session(sessions, userStores, middleware.SessionOptions{
			TTL:          cfg.SessionTTL,
			CookieSecure: cfg.CookieSecure,
		}),
	})

	return r, nil
}

// devAutoLoginMiddleware monta o bypass de desenvolvimento, ou um no-op.
//
// Trava 3 (ruido) e a validacao do e-mail no boot ficam aqui. Em build sem
// `-tags dev`, DevAutoLoginCompiled e uma constante false e o compilador elimina o
// bloco inteiro — nem a validacao nem o WARN existem no binario de producao.
func devAutoLoginMiddleware(
	ctx context.Context, cfg platform.Config, log zerolog.Logger,
	auth *service.AuthService, sessions repository.SessionRepository,
) (func(http.Handler) http.Handler, error) {
	starter := service.NewDevSessionAdapter(auth, sessions, nil)
	opts := middleware.DevAutoLoginOptions{Email: cfg.DevAutoLogin, CookieSecure: cfg.CookieSecure}

	if middleware.DevAutoLoginCompiled && cfg.DevAutoLogin != "" {
		// E-mail inexistente **falha no boot**, com a mensagem apontando o caminho.
		// Criar o usuario em silencio seria pior: um admin nasceria de uma variavel de
		// ambiente.
		if _, err := starter.UserIDByEmail(ctx, cfg.DevAutoLogin); err != nil {
			return nil, fmt.Errorf(
				"DEV_AUTO_LOGIN=%q: usuario nao existe no banco. Rode `make db-seed` (ou apague a variavel): %w",
				cfg.DevAutoLogin, err)
		}

		log.Warn().
			Str("email", cfg.DevAutoLogin).
			Msg("AUTENTICACAO DESABILITADA: sessao fixa para " + cfg.DevAutoLogin)
	}

	return middleware.DevAutoLogin(starter, opts), nil
}

// serve sobe o servidor e faz shutdown gracioso no sinal.
func serve(ctx context.Context, srv *http.Server, log zerolog.Logger) error {
	errCh := make(chan error, 1)

	go func() {
		log.Info().Str("addr", srv.Addr).Msg("servidor http escutando")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("listen and serve: %w", err)
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info().Dur("timeout", shutdownTimeout).Msg("sinal recebido, encerrando")
	}

	// context.Background de proposito: o ctx do sinal ja esta cancelado, e
	// herdar dele abortaria o shutdown na hora, sem drenar as requisicoes em
	// voo. E exatamente o caso que o contextcheck nao consegue distinguir.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil { //nolint:contextcheck // ver comentario acima
		return fmt.Errorf("shutdown: %w", err)
	}
	log.Info().Msg("servidor encerrado")
	return <-errCh
}

// buildInfo le a revisao do git que o `go build` embute automaticamente.
func buildInfo() handler.BuildInfo {
	info := handler.BuildInfo{Version: version, Commit: "unknown"}

	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return info
	}
	for _, setting := range bi.Settings {
		switch setting.Key {
		case "vcs.revision":
			info.Commit = setting.Value
		case "vcs.time":
			info.CommitDate = setting.Value
		}
	}
	return info
}
