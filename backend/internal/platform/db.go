package platform

import (
	"context"
	"fmt"
	"time"

	"github.com/rs/zerolog"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const (
	// dbConnectAttempts: o Postgres do compose costuma levar alguns segundos
	// para aceitar conexao depois do `make up`.
	dbConnectAttempts = 5
	dbConnectBackoff  = 500 * time.Millisecond
	dbPingTimeout     = 2 * time.Second
)

// OpenDB conecta no Postgres via GORM, configura o pool e valida a conexao com
// ping. O connect inicial e tentado dbConnectAttempts vezes com backoff
// exponencial.
func OpenDB(ctx context.Context, cfg Config, log zerolog.Logger) (*gorm.DB, error) {
	gormCfg := &gorm.Config{
		Logger: gormlogger.New(&gormWriter{log: log}, gormlogger.Config{
			SlowThreshold:             300 * time.Millisecond,
			LogLevel:                  gormlogger.Warn,
			IgnoreRecordNotFoundError: true,
		}),
		// A API expoe `created_date`/`updated_date` por DTO; o GORM nao precisa
		// inventar nomes de coluna.
		SkipDefaultTransaction: true,
	}

	var lastErr error
	backoff := dbConnectBackoff

	for attempt := 1; attempt <= dbConnectAttempts; attempt++ {
		db, err := connectOnce(ctx, cfg, gormCfg)
		if err == nil {
			log.Info().
				Str("host", cfg.DB.Host).
				Int("port", cfg.DB.Port).
				Str("database", cfg.DB.Name).
				Int("max_open_conns", cfg.DB.MaxOpenConns).
				Msg("conectado ao postgres")
			return db, nil
		}
		lastErr = err

		if attempt == dbConnectAttempts {
			break
		}
		log.Warn().Err(err).
			Int("attempt", attempt).
			Int("of", dbConnectAttempts).
			Dur("retry_in", backoff).
			Msg("falha ao conectar no postgres, tentando de novo")

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("connect postgres cancelado: %w", ctx.Err())
		case <-time.After(backoff):
		}
		backoff *= 2
	}

	return nil, fmt.Errorf("connect postgres apos %d tentativas: %w", dbConnectAttempts, lastErr)
}

func connectOnce(ctx context.Context, cfg Config, gormCfg *gorm.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DB.DSN()), gormCfg)
	if err != nil {
		return nil, fmt.Errorf("gorm open: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("sql handle: %w", err)
	}
	sqlDB.SetMaxOpenConns(cfg.DB.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.DB.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.DB.ConnMaxLifetime)

	if err := Ping(ctx, db); err != nil {
		// Fecha o pool: sem isso cada tentativa perdida vaza conexoes.
		_ = sqlDB.Close()
		return nil, err
	}
	return db, nil
}

// Ping verifica se o banco responde, com timeout curto. Usado no boot e em
// GET /api/ready.
func Ping(ctx context.Context, db *gorm.DB) error {
	ctx, cancel := context.WithTimeout(ctx, dbPingTimeout)
	defer cancel()

	var one int
	if err := db.WithContext(ctx).Raw("SELECT 1").Scan(&one).Error; err != nil {
		return fmt.Errorf("ping postgres: %w", err)
	}
	if one != 1 {
		return fmt.Errorf("ping postgres: SELECT 1 devolveu %d", one)
	}
	return nil
}

// CloseDB fecha o pool de conexoes.
func CloseDB(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("sql handle: %w", err)
	}
	if err := sqlDB.Close(); err != nil {
		return fmt.Errorf("close pool: %w", err)
	}
	return nil
}

// gormWriter manda os avisos do GORM (query lenta, por exemplo) para o zerolog,
// em vez de para o stdout cru.
type gormWriter struct{ log zerolog.Logger }

func (w *gormWriter) Printf(format string, args ...any) {
	w.log.Warn().Str("component", "gorm").Msgf(format, args...)
}
