// Command cli tem as operacoes administrativas que nao passam pela API.
//
//	create-admin   --email --password [--name]
//	promote        --email --role
//	reset-password --email [--password]
//
// O CLI e a saida de emergencia: roda com acesso ao shell e a DSN, entao nao
// aplica as travas de RBAC da API — quem chega aqui ja tem privilegio total.
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	"gorm.io/gorm"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/domain/authz"
	"planograma/backend/internal/domain/derr"
	"planograma/backend/internal/platform"
	"planograma/backend/internal/repository/postgres"
	"planograma/backend/internal/service"
)

const bootTimeout = 30 * time.Second

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "erro: %v\n", err)
		os.Exit(1)
	}
}

func usage() string {
	return `uso: cli <comando> [flags]

comandos:
  create-admin    --email <e> --password <p> [--name <n>]   cria um usuario com role admin
  promote         --email <e> --role <admin|editor|viewer>   troca a role de um usuario
  reset-password  --email <e> [--password <p>]              define senha nova e derruba as sessoes

Sem --password no reset, uma senha e gerada e impressa.`
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage())
	}

	cmd, rest := args[0], args[1:]

	switch cmd {
	case "create-admin":
		return cmdCreateAdmin(rest)
	case "promote":
		return cmdPromote(rest)
	case "reset-password":
		return cmdResetPassword(rest)
	case "-h", "--help", "help":
		fmt.Println(usage())
		return nil
	default:
		return fmt.Errorf("comando desconhecido %q\n\n%s", cmd, usage())
	}
}

// app agrupa o que os comandos precisam. Montado uma vez por execucao.
type app struct {
	auth  *service.AuthService
	users *service.UserService
	db    *gorm.DB
	log   zerolog.Logger
}

func newApp(ctx context.Context) (*app, func(), error) {
	cfg, err := platform.LoadConfig(os.Getenv)
	if err != nil {
		return nil, nil, err
	}

	// O CLI e interativo: log em nivel warn para a saida ser o resultado do
	// comando, nao o ruido de boot.
	cfg.LogLevel = "warn"
	log := platform.NewLogger(cfg)

	db, err := platform.OpenDB(ctx, cfg, log)
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		if err := platform.CloseDB(db); err != nil {
			fmt.Fprintf(os.Stderr, "aviso: falha ao fechar o pool: %v\n", err)
		}
	}

	hasher, err := crypto.NewHasher(cfg.PasswordPepper)
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("montar hasher: %w", err)
	}

	users := postgres.NewUserRepository(db)
	sessions := postgres.NewSessionRepository(db)
	userStores := postgres.NewUserStoreRepository(db)

	return &app{
		auth: service.NewAuthService(users, sessions, hasher, log, service.AuthOptions{
			SessionTTL:         cfg.SessionTTL,
			SessionAbsoluteTTL: cfg.SessionAbsoluteTTL,
		}),
		users: service.NewUserService(users, userStores, hasher, log),
		db:    db,
		log:   log,
	}, cleanup, nil
}

// withApp cuida do contexto, do boot e do cleanup.
func withApp(fn func(context.Context, *app) error) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	bootCtx, cancel := context.WithTimeout(ctx, bootTimeout)
	defer cancel()

	a, cleanup, err := newApp(bootCtx)
	if err != nil {
		return err
	}
	defer cleanup()

	return fn(ctx, a)
}

func cmdCreateAdmin(args []string) error {
	fs := flag.NewFlagSet("create-admin", flag.ContinueOnError)
	email := fs.String("email", "", "e-mail do admin (obrigatorio)")
	password := fs.String("password", "", "senha, 12 a 128 caracteres (obrigatorio)")
	name := fs.String("name", "Administrador", "nome do admin")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("flags de create-admin: %w", err)
	}
	if *email == "" || *password == "" {
		return errors.New("create-admin exige --email e --password")
	}

	return withApp(func(ctx context.Context, a *app) error {
		// Reaproveita o Register (que nasce viewer) e promove em seguida, em vez de
		// duplicar hashing e normalizacao de e-mail. Duplicar e como os dois
		// caminhos divergem meses depois em so um deles.
		user, err := a.auth.Register(ctx, service.RegisterInput{
			Name: *name, Email: *email, Password: *password,
		})
		switch {
		case err == nil:
			fmt.Printf("usuario criado: %s\n", user.Email)
		case errors.Is(err, derr.ErrConflict):
			fmt.Printf("usuario %s ja existe; promovendo\n", service.NormalizeEmail(*email))
		default:
			return err
		}

		promoted, err := a.users.SetRole(ctx, *email, authz.RoleAdmin)
		if err != nil {
			return err
		}
		fmt.Printf("admin pronto: %s (role=%s, scope_all_stores=%t, status=%s)\n",
			promoted.Email, promoted.Role, promoted.ScopeAllStores, promoted.Status)
		return nil
	})
}

func cmdPromote(args []string) error {
	fs := flag.NewFlagSet("promote", flag.ContinueOnError)
	email := fs.String("email", "", "e-mail do usuario (obrigatorio)")
	role := fs.String("role", "", "admin, editor ou viewer (obrigatorio)")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("flags de promote: %w", err)
	}
	if *email == "" || *role == "" {
		return errors.New("promote exige --email e --role")
	}

	return withApp(func(ctx context.Context, a *app) error {
		user, err := a.users.SetRole(ctx, *email, authz.Role(*role))
		if err != nil {
			return err
		}
		fmt.Printf("%s agora e %s\n", user.Email, user.Role)
		return nil
	})
}

func cmdResetPassword(args []string) error {
	fs := flag.NewFlagSet("reset-password", flag.ContinueOnError)
	email := fs.String("email", "", "e-mail do usuario (obrigatorio)")
	password := fs.String("password", "", "senha nova; se vazia, uma e gerada")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("flags de reset-password: %w", err)
	}
	if *email == "" {
		return errors.New("reset-password exige --email")
	}

	generated := false
	newPassword := *password
	if newPassword == "" {
		var err error
		newPassword, err = generatePassword()
		if err != nil {
			return err
		}
		generated = true
	}

	return withApp(func(ctx context.Context, a *app) error {
		user, err := a.auth.ResetPassword(ctx, *email, newPassword)
		if err != nil {
			return err
		}

		fmt.Printf("senha de %s trocada; todas as sessoes foram encerradas\n", user.Email)
		if generated {
			// Impresso porque nao existe SMTP neste plano: quem roda o comando
			// comunica a senha por fora.
			fmt.Printf("senha gerada: %s\n", newPassword)
		}
		return nil
	})
}

// generatePassword devolve uma senha aleatoria acima do minimo de 12 caracteres.
func generatePassword() (string, error) {
	buf := make([]byte, 18) // 24 caracteres em base64url
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("gerar senha: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
