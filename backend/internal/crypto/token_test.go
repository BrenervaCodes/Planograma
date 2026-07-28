package crypto_test

import (
	"encoding/base64"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/crypto"
)

func TestNewSessionToken(t *testing.T) {
	token, err := crypto.NewSessionToken()
	require.NoError(t, err)

	raw, err := base64.RawURLEncoding.DecodeString(token)
	require.NoError(t, err, "o token tem que ser base64url valido")
	assert.Len(t, raw, crypto.SessionTokenBytes)

	// base64url nao usa + nem /, entao vai em cookie e URL sem escaping.
	assert.NotContains(t, token, "+")
	assert.NotContains(t, token, "/")
	assert.NotContains(t, token, "=")
}

func TestNewSessionToken_NuncaRepete(t *testing.T) {
	const n = 1000
	seen := make(map[string]struct{}, n)

	for range n {
		token, err := crypto.NewSessionToken()
		require.NoError(t, err)
		_, dup := seen[token]
		require.False(t, dup, "token repetido: a fonte de aleatoriedade esta quebrada")
		seen[token] = struct{}{}
	}
}

func TestHashToken(t *testing.T) {
	hash := crypto.HashToken("token-qualquer")

	// A coluna sessions.token_hash e CHAR(64): sha256 em hex, exatamente.
	assert.Len(t, hash, 64)
	assert.Regexp(t, regexp.MustCompile(`^[0-9a-f]{64}$`), hash)
}

func TestHashToken_Deterministico(t *testing.T) {
	assert.Equal(t, crypto.HashToken("abc"), crypto.HashToken("abc"))
	assert.NotEqual(t, crypto.HashToken("abc"), crypto.HashToken("abd"))
}

// O hash nao pode conter o token: e todo o ponto de guardar so o hash no banco.
func TestHashToken_NaoContemOToken(t *testing.T) {
	token, err := crypto.NewSessionToken()
	require.NoError(t, err)
	assert.NotContains(t, crypto.HashToken(token), token)
}
