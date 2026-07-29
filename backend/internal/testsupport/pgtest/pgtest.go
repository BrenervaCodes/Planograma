// Package pgtest prepara o Postgres **real** para os testes de integracao.
//
// Nada aqui mocka banco. O ponto dos testes que usam este pacote e exatamente o
// que um fake nao consegue provar: se o SQL das migrations e valido, se `citext`
// faz o e-mail ignorar caixa, se `numeric` volta sem perder casas, se
// `numeric[]` faz round-trip, se o `FOR UPDATE` do delete conta dependencia de
// verdade.
//
// O banco e separado do de desenvolvimento (`planograma_test` por default): os
// testes truncam tabelas, e apontar isso para `planograma_dev` apagaria os dados
// de quem esta desenvolvendo.
package pgtest

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	// Registra o driver "pgx" no database/sql. O CREATE DATABASE e as migrations
	// rodam por database/sql, fora do GORM.
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// DefaultName e o banco de teste. Nunca o de desenvolvimento — ver o doc do
// pacote.
const DefaultName = "planograma_test"

const (
	migrationsDir = "db/migrations"
	// goose grava o historico aqui; o Truncate precisa preservar esta tabela, ou
	// as migrations seriam reaplicadas no meio da suite.
	gooseTable = "goose_db_version"
)

// setup roda uma vez por processo de teste: cria o banco se faltar, instala as
// extensoes e aplica as migrations. Depois disso cada teste so trunca.
var (
	setupOnce sync.Once
	shared    *gorm.DB
	setupErr  error
)

// Config le as mesmas variaveis do resto do projeto (DB_HOST, DB_PORT, DB_USER,
// DB_PASSWORD), trocando apenas o nome do banco. TEST_DB_NAME sobrescreve.
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	Name     string
	SSLMode  string
}

// LoadConfig monta a configuracao do banco de teste a partir do ambiente.
func LoadConfig() Config {
	return Config{
		Host:     env("DB_HOST", "localhost"),
		Port:     envInt("DB_PORT", 5432),
		User:     env("DB_USER", "planograma"),
		Password: env("DB_PASSWORD", "dev_password"),
		Name:     env("TEST_DB_NAME", DefaultName),
		SSLMode:  env("DB_SSL_MODE", "disable"),
	}
}

// DSN devolve a string de conexao para o banco pedido.
func (c Config) DSN(database string) string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s",
		c.User, c.Password, c.Host, c.Port, database, c.SSLMode)
}

// Open devolve a conexao com o banco de teste, ja migrado.
//
// **Falha o teste** se o Postgres nao estiver acessivel, em vez de dar skip. Um
// skip aqui deixaria a suite de integracao verde sem ter rodado nada, e o
// critério de aceite da F9 fala em testes "presentes e passando" — passar sem
// executar e o pior resultado possivel.
func Open(t *testing.T) *gorm.DB {
	t.Helper()

	setupOnce.Do(func() { shared, setupErr = prepare() })
	if setupErr != nil {
		t.Fatalf("banco de teste indisponivel: %v\n\n"+
			"suba o Postgres antes: `make up` (ou docker compose up -d postgres).\n"+
			"o banco %q e criado automaticamente.", setupErr, LoadConfig().Name)
	}
	return shared
}

func prepare() (*gorm.DB, error) {
	ctx := context.Background()
	cfg := LoadConfig()

	if err := ensureDatabase(ctx, cfg); err != nil {
		return nil, err
	}

	db, err := gorm.Open(postgres.Open(cfg.DSN(cfg.Name)), &gorm.Config{
		// Silencioso: a suite de integracao roda centenas de queries e o log do
		// GORM afogaria a saida do `go test`.
		Logger: gormlogger.Discard,
		// Mesma opcao da producao (platform.OpenDB): sem isso o GORM abre uma
		// transacao implicita em toda escrita, e os testes mediriam um caminho
		// diferente do que a API roda.
		SkipDefaultTransaction: true,
	})
	if err != nil {
		return nil, fmt.Errorf("conectar em %s: %w", cfg.Name, err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("handle sql: %w", err)
	}
	if err := pingWithTimeout(ctx, sqlDB); err != nil {
		return nil, err
	}

	if err := migrate(sqlDB); err != nil {
		return nil, err
	}
	return db, nil
}

// ensureDatabase cria o banco de teste e as extensoes.
//
// Conecta no banco `postgres` porque CREATE DATABASE nao roda de dentro do banco
// que esta sendo criado. A extensao `citext` e instalada aqui porque o
// `docker-entrypoint-initdb.d` roda **uma vez** na criacao do volume, nunca de
// novo — a migration 0001 falha sem ela.
func ensureDatabase(ctx context.Context, cfg Config) error {
	admin, err := sql.Open("pgx", cfg.DSN("postgres"))
	if err != nil {
		return fmt.Errorf("abrir conexao administrativa: %w", err)
	}
	defer func() { _ = admin.Close() }()

	if err := pingWithTimeout(ctx, admin); err != nil {
		return err
	}

	var exists bool
	if err := admin.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, cfg.Name,
	).Scan(&exists); err != nil {
		return fmt.Errorf("verificar se %s existe: %w", cfg.Name, err)
	}

	if !exists {
		// Sem placeholder: identificador nao pode ser parametro. O nome vem de
		// TEST_DB_NAME, entao passa por quoteIdent.
		if _, err := admin.ExecContext(ctx, `CREATE DATABASE `+quoteIdent(cfg.Name)); err != nil {
			return fmt.Errorf("criar %s: %w", cfg.Name, err)
		}
	}

	target, err := sql.Open("pgx", cfg.DSN(cfg.Name))
	if err != nil {
		return fmt.Errorf("abrir %s: %w", cfg.Name, err)
	}
	defer func() { _ = target.Close() }()

	if _, err := target.ExecContext(ctx, `CREATE EXTENSION IF NOT EXISTS citext`); err != nil {
		return fmt.Errorf("instalar citext em %s: %w", cfg.Name, err)
	}
	return nil
}

// migrate aplica as migrations com a **mesma** biblioteca que o `make migrate`
// usa no dev e na producao.
//
// Nao ha parser de SQL escrito a mao aqui de proposito: na F7 um splitter
// caseiro dividiu o seed por `;` antes de tirar comentarios e descartou dois
// INSERT em silencio. Rodar o goose de verdade tambem faz o teste provar algo a
// mais — que as migrations que vao para producao aplicam.
func migrate(sqlDB *sql.DB) error {
	dir, err := migrationsPath()
	if err != nil {
		return err
	}

	goose.SetTableName(gooseTable)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("dialeto goose: %w", err)
	}
	if err := goose.Up(sqlDB, dir); err != nil {
		return fmt.Errorf("aplicar migrations de %s: %w", dir, err)
	}
	return nil
}

// MigrationsPath devolve o caminho absoluto de db/migrations.
func MigrationsPath() (string, error) { return migrationsPath() }

// Scratch cria um banco descartavel, **vazio e sem migrations**, e devolve a
// conexao crua.
//
// Existe para o teste de migrations: ele derruba tudo e sobe de novo, e fazer
// isso no banco compartilhado da suite quebraria os outros testes dependendo da
// ordem de execucao. Aqui o teste fica isolado por construcao, nao por sorte.
//
// O banco e recriado a cada chamada (DROP + CREATE), entao nao carrega estado de
// execucao anterior.
func Scratch(t *testing.T, sufixo string) *sql.DB {
	t.Helper()
	ctx := t.Context()

	cfg := LoadConfig()
	nome := cfg.Name + "_" + sufixo

	admin, err := sql.Open("pgx", cfg.DSN("postgres"))
	if err != nil {
		t.Fatalf("abrir conexao administrativa: %v", err)
	}
	defer func() { _ = admin.Close() }()

	if err := pingWithTimeout(ctx, admin); err != nil {
		t.Fatalf("postgres indisponivel: %v\n\nsuba com `make up`.", err)
	}

	// WITH (FORCE) derruba conexao pendurada de uma execucao interrompida; sem
	// isso o DROP fica esperando para sempre.
	if _, err := admin.ExecContext(ctx, `DROP DATABASE IF EXISTS `+quoteIdent(nome)+` WITH (FORCE)`); err != nil {
		t.Fatalf("derrubar %s: %v", nome, err)
	}
	if _, err := admin.ExecContext(ctx, `CREATE DATABASE `+quoteIdent(nome)); err != nil {
		t.Fatalf("criar %s: %v", nome, err)
	}

	db, err := sql.Open("pgx", cfg.DSN(nome))
	if err != nil {
		t.Fatalf("abrir %s: %v", nome, err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := pingWithTimeout(ctx, db); err != nil {
		t.Fatalf("ping em %s: %v", nome, err)
	}
	if _, err := db.ExecContext(ctx, `CREATE EXTENSION IF NOT EXISTS citext`); err != nil {
		t.Fatalf("instalar citext em %s: %v", nome, err)
	}
	return db
}

// TablesOf lista as tabelas da aplicacao numa conexao crua.
func TablesOf(t *testing.T, db *sql.DB) []string {
	t.Helper()

	rows, err := db.QueryContext(t.Context(), `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
		ORDER BY table_name
	`)
	if err != nil {
		t.Fatalf("listar tabelas: %v", err)
	}
	defer func() { _ = rows.Close() }()

	var out []string
	for rows.Next() {
		var nome string
		if err := rows.Scan(&nome); err != nil {
			t.Fatalf("ler nome de tabela: %v", err)
		}
		out = append(out, nome)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterar tabelas: %v", err)
	}
	return out
}

// migrationsPath sobe do diretorio do teste ate achar o go.mod.
//
// Caminho relativo fixo nao serve: os testes de integracao moram em pacotes de
// profundidades diferentes (`test/integration` e `cmd/api`), e o `go test` roda
// cada um com o cwd no proprio diretorio.
func migrationsPath() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("cwd: %w", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, migrationsDir), nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod nao encontrado subindo de %s", dir)
		}
		dir = parent
	}
}

// Reset limpa todas as tabelas da aplicacao e devolve o banco pronto para o
// teste.
//
// O isolamento e por truncate, e nao por transacao externa: o codigo sob teste
// abre transacao propria (o DELETE usa `FOR UPDATE` dentro de uma), e envolver
// tudo numa transacao de teste trocaria commit real por SAVEPOINT — justamente o
// caminho que queremos exercitar. Ver DECISIONS.md.
func Reset(t *testing.T) *gorm.DB {
	t.Helper()
	db := Open(t)
	Truncate(t, db)
	return db
}

// Truncate apaga o conteudo de todas as tabelas, menos o historico do goose.
//
// A lista vem do `information_schema`, nao de um slice escrito a mao: uma tabela
// nova numa migration futura entra sozinha. Uma lista fixa envelheceria em
// silencio e deixaria dado de um teste vazar para o proximo.
func Truncate(t *testing.T, db *gorm.DB) {
	t.Helper()

	var tables []string
	err := db.Raw(`
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = 'public'
		  AND table_type = 'BASE TABLE'
		  AND table_name <> ?
	`, gooseTable).Scan(&tables).Error
	if err != nil {
		t.Fatalf("listar tabelas para truncar: %v", err)
	}
	if len(tables) == 0 {
		t.Fatal("nenhuma tabela no banco de teste: as migrations nao aplicaram")
	}

	quoted := make([]string, 0, len(tables))
	for _, table := range tables {
		quoted = append(quoted, quoteIdent(table))
	}

	// CASCADE resolve as FK sem depender da ordem; RESTART IDENTITY zera as
	// sequences para um teste nao herdar id do anterior.
	stmt := "TRUNCATE TABLE " + strings.Join(quoted, ", ") + " RESTART IDENTITY CASCADE"
	if err := db.Exec(stmt).Error; err != nil {
		t.Fatalf("truncar tabelas: %v", err)
	}
}

// Tables devolve as tabelas da aplicacao presentes no banco.
func Tables(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var tables []string
	err := db.Raw(`
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
		ORDER BY table_name
	`).Scan(&tables).Error
	if err != nil {
		t.Fatalf("listar tabelas: %v", err)
	}
	return tables
}

func pingWithTimeout(ctx context.Context, db *sql.DB) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping: %w", err)
	}
	return nil
}

// quoteIdent escapa um identificador para interpolacao. Nome de tabela e de
// banco nao podem ir como placeholder, e um deles vem de variavel de ambiente.
func quoteIdent(name string) string {
	out := make([]rune, 0, len(name)+2)
	out = append(out, '"')
	for _, r := range name {
		if r == '"' {
			out = append(out, '"')
		}
		out = append(out, r)
	}
	return string(append(out, '"'))
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
