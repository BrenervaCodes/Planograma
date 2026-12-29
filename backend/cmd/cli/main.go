// Command cli reúne as tarefas de operação que não passam pela API: dados de
// demonstração, redefinição de senha e o código MFA da conta de demonstração.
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
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/rs/zerolog"
	"gorm.io/gorm"

	"planograma/backend/internal/app"
	"planograma/backend/internal/crypto"
	"planograma/backend/internal/platform"
	"planograma/backend/internal/storage"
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
  seed            [--reset]                      cria os dados de demonstração (--reset apaga tudo antes)
  reset-password  --email <e> [--password <p>]   define senha nova e derruba as sessões
  totp            --email <e>                    mostra o código MFA atual da conta

Sem --password no reset, uma senha é gerada e impressa.`
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage())
	}
	cfg, err := platform.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log := zerolog.New(os.Stderr).Level(zerolog.WarnLevel)
	bootCtx, cancel := context.WithTimeout(ctx, bootTimeout)
	defer cancel()
	db, err := platform.OpenDB(bootCtx, cfg, log)
	if err != nil {
		return err
	}
	defer func() { _ = platform.CloseDB(db) }()

	hasher, err := crypto.NewHasher(cfg.PasswordPepper)
	if err != nil {
		return err
	}
	files, err := storage.NewFS(cfg.UploadDir)
	if err != nil {
		return err
	}
	api := app.New(db, log, hasher, files, app.Options{})

	switch args[0] {
	case "seed":
		return seed(ctx, api, args[1:])
	case "reset-password":
		return resetPassword(ctx, db, hasher, args[1:])
	case "totp":
		return totp(ctx, db, args[1:])
	default:
		return errors.New(usage())
	}
}

func seed(ctx context.Context, api *app.API, args []string) error {
	fs := flag.NewFlagSet("seed", flag.ContinueOnError)
	reset := fs.Bool("reset", false, "apaga todos os dados antes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *reset {
		if err := api.ResetDemo(ctx); err != nil {
			return err
		}
		fmt.Println("Dados apagados e demonstração recriada.")
		return nil
	}
	exists, err := api.HasDemoData(ctx)
	if err != nil {
		return err
	}
	if exists {
		fmt.Println("O banco já tem empresas cadastradas; nada a fazer. Use --reset para recriar a demonstração.")
		return nil
	}
	if err := api.SeedDemo(ctx); err != nil {
		return err
	}
	fmt.Printf("Demonstração criada. Entre com mariana@demo.prateleira.test e a senha %s.\n", app.DemoPassword)
	return nil
}

func resetPassword(ctx context.Context, db *gorm.DB, hasher *crypto.Hasher, args []string) error {
	fs := flag.NewFlagSet("reset-password", flag.ContinueOnError)
	email := fs.String("email", "", "e-mail do usuário")
	password := fs.String("password", "", "senha nova (gerada se vazia)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*email) == "" {
		return errors.New("informe --email")
	}
	generated := *password == ""
	if generated {
		raw := make([]byte, 18)
		if _, err := rand.Read(raw); err != nil {
			return err
		}
		*password = base64.RawURLEncoding.EncodeToString(raw)
	}
	if n := utf8.RuneCountInString(*password); n < app.PasswordMinLen || n > app.PasswordMaxLen {
		return fmt.Errorf("a senha precisa ter entre %d e %d caracteres", app.PasswordMinLen, app.PasswordMaxLen)
	}
	hash, err := hasher.Hash(*password)
	if err != nil {
		return err
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec("UPDATE users SET password_hash = ?, updated_at = NOW() WHERE email = ? AND deleted_at IS NULL", hash, *email)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return fmt.Errorf("usuário %s não encontrado", *email)
		}
		if err := tx.Exec("DELETE FROM sessions WHERE user_id = (SELECT id FROM users WHERE email = ? AND deleted_at IS NULL)", *email).Error; err != nil {
			return err
		}
		if generated {
			fmt.Printf("Senha nova de %s: %s\n", *email, *password)
		} else {
			fmt.Printf("Senha de %s atualizada.\n", *email)
		}
		return nil
	})
}

func totp(ctx context.Context, db *gorm.DB, args []string) error {
	fs := flag.NewFlagSet("totp", flag.ContinueOnError)
	email := fs.String("email", "", "e-mail do usuário")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var secret *string
	if err := db.WithContext(ctx).Raw("SELECT mfa_secret FROM users WHERE email = ? AND deleted_at IS NULL", *email).Scan(&secret).Error; err != nil {
		return err
	}
	if secret == nil || *secret == "" {
		return fmt.Errorf("a conta %s não usa MFA", *email)
	}
	code, err := app.TOTPCode(*secret, time.Now())
	if err != nil {
		return err
	}
	remaining := 30 - time.Now().Unix()%30
	fmt.Printf("%s (válido por mais %d s)\n", code, remaining)
	return nil
}
