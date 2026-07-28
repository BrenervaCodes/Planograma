package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

// SessionTokenBytes: 32 bytes de entropia. O token e o unico segredo que
// autentica a sessao, entao nao ha motivo para economizar aqui.
const SessionTokenBytes = 32

// NewSessionToken gera o token em claro que vai no cookie. O banco nunca ve
// este valor — so o sha256 dele.
func NewSessionToken() (string, error) {
	buf := make([]byte, SessionTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("gerar token de sessao: %w", err)
	}
	// base64url: seguro em cookie e em URL, sem precisar de escaping.
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// HashToken devolve o sha256 do token em hex (64 caracteres), que e o que a
// coluna sessions.token_hash CHAR(64) guarda.
//
// sha256 puro basta aqui, sem KDF: o token tem 32 bytes de entropia aleatoria,
// entao nao existe ataque de dicionario contra ele — o custo alto do Argon2 se
// justifica para senha escolhida por humano, nao para isto.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
