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

	"planograma/backend/internal/app"
	"planograma/backend/internal/crypto"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/handler"
	"planograma/backend/internal/middleware"
	"planograma/backend/internal/platform"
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

	router, _, err := newRouter(ctx, cfg, log, db)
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
func newRouter(ctx context.Context, cfg platform.Config, log zerolog.Logger, db *gorm.DB) (http.Handler, *app.API, error) {
	hasher, err := crypto.NewHasher(cfg.PasswordPepper)
	if err != nil {
		return nil, nil, fmt.Errorf("montar hasher de senha: %w", err)
	}
	files, err := storage.NewFS(cfg.UploadDir)
	if err != nil {
		return nil, nil, err
	}
	log.Info().Str("upload_dir", files.Root()).Msg("storage de arquivos em disco")

	if cfg.DevReset && app.DevResetCompiled {
		log.Warn().Msg("DEV_RESET=true: POST /api/_dev/reset apaga e recria os dados de demonstração")
	}

	authLimiter := middleware.NewLimiter(cfg.RateLimitAuth, nil)
	globalLimiter := middleware.NewLimiter(cfg.RateLimitGlobal, nil)
	api := app.New(db, log, hasher, files, app.Options{
		SessionTTL:         cfg.SessionTTL,
		SessionAbsoluteTTL: cfg.SessionAbsoluteTTL,
		CookieSecure:       cfg.CookieSecure,
		MaxUploadBytes:     cfg.MaxUploadBytes,
		ImportDelay:        cfg.ImportDelay,
		RevealTokens:       !cfg.IsProduction(),
		DevReset:           cfg.DevReset,
	}).WithLoginLimiter(credentialLimiter{middleware.NewLimiter(cfg.RateLimitAuth, nil)})

	health := handler.NewHealthHandler(
		func(ctx context.Context) error { return platform.Ping(ctx, db) },
		buildInfo(),
	)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP(cfg.TrustedProxies))
	r.Use(middleware.Logger(log))
	r.Use(middleware.Recovery)
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.CORS(cfg.CORSAllowedOrigins))

	// Caminho inexistente responde JSON, como o resto da API.
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		platform.WriteError(w, req, derr.NotFound("Recurso não encontrado."))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		platform.WriteError(w, req, derr.NotFound("Recurso não encontrado."))
	})

	// Probes: públicos e fora do rate limit (um health barrado por 429 seria
	// lido como serviço morto).
	r.Get("/api/health", health.Health)
	r.Get("/api/ready", health.Ready)
	r.Get("/api/version", health.Version)

	api.Mount(r, app.MountDeps{
		GlobalLimiter: globalLimiter,
		AuthLimiter:   authLimiter,
		JSONBodyLimit: cfg.MaxJSONBodyBytes,
	})
	api.Start(ctx)
	return r, api, nil
}

// credentialLimiter adapta o Limiter ao limite por credencial do login.
type credentialLimiter struct{ l *middleware.Limiter }

func (c credentialLimiter) Allow(key string) bool { return c.l.Allow(key).Allowed }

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
