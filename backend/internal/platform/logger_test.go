package platform_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/platform"
)

// O F2 exige um teste que falhe se um campo sensivel aparecer na saida do log.
// Este e ele.
func TestLogger_RedigeCamposSensiveis(t *testing.T) {
	const segredo = "senha-super-secreta-do-usuario"

	tests := []struct {
		name string
		emit func(zerolog.Logger)
	}{
		{"password", func(l zerolog.Logger) { l.Info().Str("password", segredo).Msg("x") }},
		{"new_password", func(l zerolog.Logger) { l.Info().Str("new_password", segredo).Msg("x") }},
		{"current_password", func(l zerolog.Logger) { l.Info().Str("current_password", segredo).Msg("x") }},
		{"password_hash", func(l zerolog.Logger) { l.Info().Str("password_hash", segredo).Msg("x") }},
		{"PasswordHash maiusculo", func(l zerolog.Logger) { l.Info().Str("PasswordHash", segredo).Msg("x") }},
		{"token", func(l zerolog.Logger) { l.Info().Str("token", segredo).Msg("x") }},
		{"session_token", func(l zerolog.Logger) { l.Info().Str("session_token", segredo).Msg("x") }},
		{"cookie", func(l zerolog.Logger) { l.Info().Str("cookie", segredo).Msg("x") }},
		{"Cookie header", func(l zerolog.Logger) { l.Info().Str("Cookie", segredo).Msg("x") }},
		{"authorization", func(l zerolog.Logger) { l.Info().Str("authorization", segredo).Msg("x") }},
		{"secret", func(l zerolog.Logger) { l.Info().Str("session_secret", segredo).Msg("x") }},
		{"pepper", func(l zerolog.Logger) { l.Info().Str("password_pepper", segredo).Msg("x") }},
		{
			"corpo inteiro logado de uma vez",
			func(l zerolog.Logger) {
				l.Info().Interface("body", map[string]any{
					"email":    "ana@example.com",
					"password": segredo,
				}).Msg("x")
			},
		},
		{
			"aninhado dentro de array",
			func(l zerolog.Logger) {
				l.Info().Interface("users", []any{
					map[string]any{"email": "ana@example.com", "password": segredo},
				}).Msg("x")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			tt.emit(platform.NewLoggerTo(&buf, zerolog.DebugLevel))

			out := buf.String()
			assert.NotContains(t, out, segredo, "o valor sensivel vazou no log: %s", out)
			assert.Contains(t, out, "[REDACTED]")
			assert.True(t, json.Valid(bytes.TrimSpace(buf.Bytes())),
				"a linha redigida continua sendo JSON valido: %s", out)
		})
	}
}

// A redacao nao pode apagar o que serve para investigar.
func TestLogger_NaoRedigeCamposUteis(t *testing.T) {
	var buf bytes.Buffer
	log := platform.NewLoggerTo(&buf, zerolog.DebugLevel)

	log.Info().
		Str("request_id", "req-123").
		Str("user_id", "0f8fad5b-d9cb-469f-a165-70867728950e").
		Str("session_id", "3f2504e0-4f89-11d3-9a0c-0305e82c3301").
		Str("email", "ana@example.com").
		Str("route", "/api/auth/login").
		Int("status", 401).
		Msg("request")

	out := buf.String()
	assert.Contains(t, out, "req-123")
	assert.Contains(t, out, "0f8fad5b-d9cb-469f-a165-70867728950e")
	// session_id e um UUID, nao um segredo: redigi-lo destruiria a capacidade de
	// correlacionar sessoes no log. O que importa e o *token*.
	assert.Contains(t, out, "3f2504e0-4f89-11d3-9a0c-0305e82c3301")
	assert.Contains(t, out, "ana@example.com")
	assert.Contains(t, out, "/api/auth/login")
	assert.NotContains(t, out, "[REDACTED]")
}

// O caminho comum (nenhum campo sensivel) passa sem alteracao nenhuma.
func TestLogger_LinhaLimpaPassaIntacta(t *testing.T) {
	var buf bytes.Buffer
	log := platform.NewLoggerTo(&buf, zerolog.DebugLevel)
	log.Info().Str("route", "/api/health").Int("status", 200).Msg("request")

	var line map[string]any
	require.NoError(t, json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &line))
	assert.Equal(t, "/api/health", line["route"])
	assert.Equal(t, float64(200), line["status"])
	assert.Equal(t, "request", line["message"])
	assert.Contains(t, line, "time")
}

func TestLogger_RespeitaONivel(t *testing.T) {
	var buf bytes.Buffer
	log := platform.NewLoggerTo(&buf, zerolog.WarnLevel)

	log.Debug().Msg("nao deve sair")
	log.Info().Msg("nao deve sair")
	log.Warn().Msg("deve sair")

	out := buf.String()
	assert.NotContains(t, out, "nao deve sair")
	assert.Contains(t, out, "deve sair")
	assert.Equal(t, 1, strings.Count(strings.TrimSpace(out), "\n")+1)
}

func TestNewLogger_FormatoConsole(t *testing.T) {
	cfg, err := platform.LoadConfig(func(key string) string {
		switch key {
		case "LOG_FORMAT":
			return "console"
		case "SESSION_SECRET", "PASSWORD_PEPPER":
			return "0123456789012345678901234567890123456789"
		default:
			return ""
		}
	})
	require.NoError(t, err)

	// Nao inspecionamos a saida (vai para o stdout do processo); garantimos que
	// montar o logger nos dois formatos nao entra em panico.
	log := platform.NewLogger(cfg)
	assert.NotPanics(t, func() { log.Info().Msg("ok") })
}
