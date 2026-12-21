package main

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A rota POST /api/_dev/reset (apaga e recria os dados) só existe em build com
// `-tags dev`. A trava de verdade é a build tag (internal/app/dev_off.go), mas ela
// depende de ninguém passar a tag no build de entrega: este teste lê o Dockerfile
// e o Makefile e falha se alguém passar.
func TestBuildDeEntregaNaoUsaTagsDev(t *testing.T) {
	t.Run("Dockerfile", func(t *testing.T) {
		for _, line := range commandLines(t, "../../Dockerfile", "#") {
			assert.NotContains(t, line, "-tags dev",
				"a imagem nao pode compilar com o bypass dentro: %q", line)
		}
	})

	t.Run("Makefile", func(t *testing.T) {
		// No Makefile a tag e legitima em `run` e `test-dev`. O que nao pode e o
		// target que produz o binario de entrega.
		for _, line := range commandLines(t, "../../Makefile", "#") {
			if !strings.Contains(line, "-tags dev") {
				continue
			}
			assert.NotContains(t, line, "-o bin/api",
				"o target de build nao pode passar -tags dev: %q", line)
		}
	})
}

// commandLines devolve as linhas de um arquivo que nao sao comentario nem vazias.
func commandLines(t *testing.T, path, commentPrefix string) []string {
	t.Helper()

	raw, err := os.ReadFile(path)
	require.NoError(t, err, "nao consegui ler %s", path)

	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		// No Makefile o comentario de recipe vem como `@#`.
		if trimmed == "" || strings.HasPrefix(trimmed, commentPrefix) || strings.HasPrefix(trimmed, "@#") {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

