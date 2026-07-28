package platform

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

// redactedValue substitui o valor de qualquer campo sensivel.
const redactedValue = "[REDACTED]"

// sensitiveFragments sao os pedacos de nome de campo cujo valor nunca pode
// aparecer no log. A comparacao e por substring em minusculas, entao `password`
// pega `password`, `new_password`, `password_hash` e `PasswordHash`.
//
// `session` de proposito nao esta na lista: `session_id` e um UUID, nao um
// segredo, e redigi-lo cegamente destruiria a capacidade de correlacionar
// sessoes no log. O que importa e o *token*, coberto por `token`, e o header
// inteiro, coberto por `cookie`.
var sensitiveFragments = []string{
	"password", "token", "secret", "pepper", "cookie", "authorization", "credential",
}

// NewLogger monta o logger raiz. LOG_FORMAT=console imprime legivel para humano;
// qualquer outro valor imprime JSON, que e o formato esperado fora de dev.
//
// Toda linha sai com `time`, `level` e `msg`. O campo `request_id` e adicionado
// pelo logger derivado por requisicao (middleware.Logger) — linhas de boot, que
// acontecem antes de existir qualquer requisicao, nao tem esse campo.
//
// A saida passa por um redator: se alguem logar `password` ou `token`, por
// descuido ou por um `Interface("body", req)`, o valor sai como [REDACTED]. E
// rede de seguranca, nao licenca para logar segredo.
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

	return NewLoggerTo(out, level)
}

// NewLoggerTo monta um logger com a mesma redacao, escrevendo em out. Existe para
// os testes conseguirem inspecionar a saida.
func NewLoggerTo(out io.Writer, level zerolog.Level) zerolog.Logger {
	return zerolog.New(&redactingWriter{next: out}).Level(level).With().Timestamp().Logger()
}

// redactingWriter recebe as linhas JSON do zerolog, apaga valores sensiveis e
// repassa adiante (stdout ou o ConsoleWriter).
type redactingWriter struct{ next io.Writer }

func (w *redactingWriter) Write(p []byte) (int, error) {
	if !hasSensitiveKey(p) {
		// Caminho comum: nenhum parse, nenhuma alocacao extra.
		return w.next.Write(p)
	}

	var parsed map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(p), &parsed); err != nil {
		// Nao conseguimos entender a linha. Escrever cru arriscaria vazar o
		// segredo que o pre-check indicou, entao emitimos so o aviso.
		if _, err := w.next.Write([]byte(
			`{"level":"error","message":"linha de log ilegivel foi descartada pelo redator"}` + "\n",
		)); err != nil {
			return 0, err
		}
		return len(p), nil
	}

	redactInPlace(parsed)

	clean, err := json.Marshal(parsed)
	if err != nil {
		return 0, err
	}
	if _, err := w.next.Write(append(clean, '\n')); err != nil {
		return 0, err
	}
	// Contrato de io.Writer: quem chamou espera len(p) quando nao houve erro.
	return len(p), nil
}

// hasSensitiveKey e o pre-check barato que evita parsear toda linha de log.
func hasSensitiveKey(p []byte) bool {
	lower := bytes.ToLower(p)
	for _, frag := range sensitiveFragments {
		if bytes.Contains(lower, []byte(frag)) {
			return true
		}
	}
	return false
}

func redactInPlace(v any) {
	switch node := v.(type) {
	case map[string]any:
		for key, value := range node {
			if isSensitiveKey(key) {
				node[key] = redactedValue
				continue
			}
			redactInPlace(value)
		}
	case []any:
		// Mapas e slices sao referencias: mutar em profundidade basta.
		for _, value := range node {
			redactInPlace(value)
		}
	}
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, frag := range sensitiveFragments {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}
