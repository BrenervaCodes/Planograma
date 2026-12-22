// Package app implementa a API HTTP consumida pelo frontend da Prateleira.
//
// O contrato está em docs/API_ENDPOINTS.md, docs/API_CONTRACTS.md e
// docs/openapi.yaml, na raiz do repositório. Os handlers MSW em src/mocks/ são
// a referência executável das regras: cada módulo deste pacote reproduz, com
// persistência no Postgres, o que o mock correspondente faz em memória.
//
// Organização: um arquivo por módulo (auth.go, workspace.go, operations.go,
// catalog.go, imports.go, queries.go, planning.go, approvals.go), cada um com
// uma função *Routes que devolve as rotas do módulo. Routes junta todas, e
// Mount aplica a cadeia de middlewares por rota.
package app

import (
	"context"
	"time"

	"github.com/rs/zerolog"
	"gorm.io/gorm"

	"planograma/backend/internal/crypto"
	"planograma/backend/internal/storage"
)

// Options reúne o que a API precisa da configuração.
type Options struct {
	SessionTTL         time.Duration
	SessionAbsoluteTTL time.Duration
	CookieSecure       bool
	MaxUploadBytes     int64
	// ImportDelay é o intervalo entre agendar e gravar uma importação. O
	// processamento é assíncrono (o frontend consulta o job até concluir).
	ImportDelay time.Duration
	// RevealTokens registra no log os tokens de recuperação e verificação de
	// e-mail. Só fora de produção: não existe serviço de e-mail.
	RevealTokens bool
	// DevReset habilita POST /api/_dev/reset (recria os dados de demonstração),
	// usado pelos testes e2e contra a API real. Só tem efeito em build -tags dev.
	DevReset bool
}

// API guarda as dependências dos handlers.
type API struct {
	db      *gorm.DB
	log     zerolog.Logger
	hasher  *crypto.Hasher
	files   *storage.FS
	opts    Options
	now     func() time.Time
	limiter loginLimiter
}

// loginLimiter limita tentativas por credencial (e-mail), além do limite por IP
// que a rota já aplica. nil desliga.
type loginLimiter interface {
	Allow(key string) bool
}

// New monta a API.
func New(db *gorm.DB, log zerolog.Logger, hasher *crypto.Hasher, files *storage.FS, opts Options) *API {
	if opts.ImportDelay == 0 {
		opts.ImportDelay = 900 * time.Millisecond
	}
	return &API{db: db, log: log, hasher: hasher, files: files, opts: opts, now: time.Now}
}

// WithLoginLimiter liga o limite por credencial no login.
func (a *API) WithLoginLimiter(l loginLimiter) *API {
	a.limiter = l
	return a
}

// WithClock troca o relógio (testes).
func (a *API) WithClock(now func() time.Time) *API {
	a.now = now
	return a
}

// DB expõe a conexão (seed, CLI e testes).
func (a *API) DB() *gorm.DB { return a.db }

// Start sobe as rotinas de fundo (processamento das importações agendadas).
// Param quando ctx é cancelado.
func (a *API) Start(ctx context.Context) {
	go a.runImportWorker(ctx)
}
