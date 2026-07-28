package platform

import (
	"io"
	"os"
	"time"

	"github.com/rs/zerolog"
)

// NewLogger monta o logger raiz. LOG_FORMAT=console imprime legivel para humano;
// qualquer outro valor imprime JSON, que e o formato esperado fora de dev.
//
// Toda linha sai com `time`, `level` e `msg`. O campo `request_id` e adicionado
// pelo logger derivado por requisicao (middleware.Logger) — linhas de boot, que
// acontecem antes de existir qualquer requisicao, nao tem esse campo.
func NewLogger(cfg Config) zerolog.Logger {
	zerolog.TimeFieldFormat = time.RFC3339Nano

	level, err := zerolog.ParseLevel(cfg.LogLevel)
	if err != nil {
		// LoadConfig ja validou LOG_LEVEL; isto e so uma rede de seguranca.
		level = zerolog.InfoLevel
	}

	var out io.Writer = os.Stdout
	if cfg.LogFormat == "console" {
		out = zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339}
	}

	return zerolog.New(out).Level(level).With().Timestamp().Logger()
}
