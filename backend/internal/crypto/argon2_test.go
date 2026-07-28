package crypto_test

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/argon2"

	"planograma/backend/internal/crypto"
)

const testPepper = "pepper-de-teste-com-mais-de-32-bytes"

func newHasher(t *testing.T) *crypto.Hasher {
	t.Helper()
	h, err := crypto.NewHasher(testPepper)
	require.NoError(t, err)
	return h
}

func TestHash_FormatoAutoDescritivo(t *testing.T) {
	h := newHasher(t)

	encoded, err := h.Hash("senha_com_12_ou_mais")
	require.NoError(t, err)

	// O formato tem que carregar os parametros, senao Verify nao sabe com o que
	// recomputar e mudar o custo invalidaria toda senha antiga.
	assert.Regexp(t,
		regexp.MustCompile(`^\$argon2id\$v=19\$m=65536,t=3,p=4\$[A-Za-z0-9+/]+\$[A-Za-z0-9+/]+$`),
		encoded)
}

func TestHash_SaltAleatorioPorChamada(t *testing.T) {
	h := newHasher(t)

	a, err := h.Hash("mesma_senha_aqui")
	require.NoError(t, err)
	b, err := h.Hash("mesma_senha_aqui")
	require.NoError(t, err)

	// Mesmo com senha igual os hashes diferem: sem isso, hashes iguais no banco
	// revelariam quem usa a mesma senha.
	assert.NotEqual(t, a, b)
}

func TestVerify(t *testing.T) {
	h := newHasher(t)
	encoded, err := h.Hash("senha_correta_123")
	require.NoError(t, err)

	tests := []struct {
		name     string
		password string
		want     bool
	}{
		{"senha correta", "senha_correta_123", true},
		{"senha errada", "senha_errada_1234", false},
		{"senha vazia", "", false},
		{"prefixo da senha correta", "senha_correta_12", false},
		{"diferenca de caixa", "Senha_Correta_123", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok, needsRehash, err := h.Verify(tt.password, encoded)
			require.NoError(t, err)
			assert.Equal(t, tt.want, ok)
			assert.False(t, needsRehash, "parametros atuais nao pedem rehash")
		})
	}
}

// O pepper e o que torna o banco vazado insuficiente para atacar offline: com
// outro pepper, a mesma senha nao confere.
func TestVerify_PepperDiferenteNaoConfere(t *testing.T) {
	h1 := newHasher(t)
	encoded, err := h1.Hash("senha_com_12_ou_mais")
	require.NoError(t, err)

	h2, err := crypto.NewHasher("outro-pepper-com-mais-de-32-bytes-aqui")
	require.NoError(t, err)

	ok, _, err := h2.Verify("senha_com_12_ou_mais", encoded)
	require.NoError(t, err)
	assert.False(t, ok)
}

// Hash gerado com parametros antigos ainda confere, mas pede rehash.
func TestVerify_ParametrosAntigosPedemRehash(t *testing.T) {
	h := newHasher(t)
	current, err := h.Hash("senha_com_12_ou_mais")
	require.NoError(t, err)

	// Rebaixa apenas o custo declarado e recalcula o hash com ele: e o que um
	// registro antigo, criado antes de aumentarmos o custo, pareceria.
	weak := legacyHash(t, h, "senha_com_12_ou_mais")

	ok, needsRehash, err := h.Verify("senha_com_12_ou_mais", weak)
	require.NoError(t, err)
	assert.True(t, ok, "a senha continua correta")
	assert.True(t, needsRehash, "o custo desatualizado tem que pedir rehash")

	ok, needsRehash, err = h.Verify("senha_com_12_ou_mais", current)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.False(t, needsRehash)
}

func TestVerify_HashInvalido(t *testing.T) {
	h := newHasher(t)
	valid, err := h.Hash("senha_com_12_ou_mais")
	require.NoError(t, err)
	parts := strings.Split(valid, "$")

	tests := map[string]string{
		"vazio":              "",
		"sem os campos":      "$argon2id$v=19",
		"algoritmo errado":   "$argon2i$v=19$m=65536,t=3,p=4$" + parts[4] + "$" + parts[5],
		"versao errada":      "$argon2id$v=16$m=65536,t=3,p=4$" + parts[4] + "$" + parts[5],
		"parametros zerados": "$argon2id$v=19$m=0,t=0,p=0$" + parts[4] + "$" + parts[5],
		"salt nao base64":    "$argon2id$v=19$m=65536,t=3,p=4$nao!base64!$" + parts[5],
		"texto solto":        "senha-em-texto-plano",
		"bcrypt":             "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy",
	}

	for name, bad := range tests {
		t.Run(name, func(t *testing.T) {
			ok, _, err := h.Verify("senha_com_12_ou_mais", bad)
			assert.False(t, ok)
			require.Error(t, err)
			assert.ErrorIs(t, err, crypto.ErrInvalidHash,
				"hash ilegivel e falha de integridade, nao senha errada")
		})
	}
}

func TestNewHasher_RecusaPepperVazio(t *testing.T) {
	_, err := crypto.NewHasher("")
	require.Error(t, err)
}

// VerifyDummy existe para o login gastar o mesmo tempo quando o e-mail nao
// existe. Aqui so garantimos que ele roda sem panic e nao vaza nada.
func TestVerifyDummy_NaoEntraEmPanico(t *testing.T) {
	h := newHasher(t)
	assert.NotPanics(t, func() { h.VerifyDummy("qualquer_senha_aqui") })
	assert.NotPanics(t, func() { h.VerifyDummy("") })
}

// legacyHash monta na mao um hash com custo menor que o atual — o que um
// registro criado antes de aumentarmos os parametros pareceria.
//
// Feito com argon2 direto em vez de expor um HashWithParams na API do pacote: o
// codigo de producao nao deve ganhar um construtor de hash fraco so para o teste
// existir.
func legacyHash(t *testing.T, _ *crypto.Hasher, password string) string {
	t.Helper()

	const (
		legacyMemory  uint32 = 32 * 1024
		legacyTime    uint32 = 2
		legacyThreads uint8  = 2
		legacyKeyLen  uint32 = 32
	)

	salt := make([]byte, 16)
	_, err := rand.Read(salt)
	require.NoError(t, err)

	// Mesma ordem de concatenacao do pacote: senha + pepper.
	key := argon2.IDKey([]byte(password+testPepper), salt, legacyTime, legacyMemory, legacyThreads, legacyKeyLen)

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, legacyMemory, legacyTime, legacyThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	)
}

func TestErrInvalidHash_EhSentinela(t *testing.T) {
	h := newHasher(t)
	_, _, err := h.Verify("x", "lixo")
	require.Error(t, err)
	assert.True(t, errors.Is(err, crypto.ErrInvalidHash))
}
