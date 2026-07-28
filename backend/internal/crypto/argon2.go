// Package crypto concentra hashing de senha e geracao de token de sessao.
package crypto

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Parametros atuais do Argon2id. Ficam gravados em cada hash, e Verify recomputa
// com os parametros *lidos do hash armazenado* — por isso mudar estes valores nao
// invalida senha antiga: o login detecta a diferenca e faz rehash.
const (
	argon2Time    uint32 = 3
	argon2Memory  uint32 = 64 * 1024 // KiB
	argon2Threads uint8  = 4
	argon2SaltLen uint32 = 16
	argon2KeyLen  uint32 = 32
)

// ErrInvalidHash indica hash armazenado ilegivel (formato, versao ou base64).
// E falha de integridade dos dados, nao senha errada.
var ErrInvalidHash = errors.New("hash de senha em formato invalido")

// Hasher aplica Argon2id com um pepper global.
//
// O pepper vem de PASSWORD_PEPPER e e concatenado a senha antes do hash. Ele
// **nunca** vai para o banco: com o banco vazado mas o pepper intacto, os hashes
// nao sao atacaveis offline.
type Hasher struct {
	pepper []byte

	// dummyHash e um hash valido de uma senha aleatoria, usado por VerifyDummy
	// para gastar o mesmo tempo de CPU quando o e-mail nao existe.
	dummyHash string
}

// NewHasher monta o hasher. Falha se o pepper for vazio (config ja garante 32+
// bytes) ou se nao der para gerar o hash dummy.
func NewHasher(pepper string) (*Hasher, error) {
	if pepper == "" {
		return nil, errors.New("pepper vazio")
	}
	h := &Hasher{pepper: []byte(pepper)}

	filler := make([]byte, 32)
	if _, err := rand.Read(filler); err != nil {
		return nil, fmt.Errorf("gerar senha dummy: %w", err)
	}
	dummy, err := h.Hash(base64.RawURLEncoding.EncodeToString(filler))
	if err != nil {
		return nil, fmt.Errorf("gerar hash dummy: %w", err)
	}
	h.dummyHash = dummy
	return h, nil
}

// Hash devolve o hash no formato auto-descritivo
// `$argon2id$v=19$m=65536,t=3,p=4$<salt_b64>$<hash_b64>`.
func (h *Hasher) Hash(password string) (string, error) {
	salt := make([]byte, argon2SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("gerar salt: %w", err)
	}

	key := argon2.IDKey(h.peppered(password), salt, argon2Time, argon2Memory, argon2Threads, argon2KeyLen)

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argon2Memory, argon2Time, argon2Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// Verify confere a senha contra o hash armazenado.
//
// needsRehash fica true quando o hash foi gerado com parametros diferentes dos
// atuais — o login troca o hash de forma transparente nesse caso, sem pedir nada
// ao usuario.
func (h *Hasher) Verify(password, encoded string) (ok bool, needsRehash bool, err error) {
	p, salt, want, err := decodeHash(encoded)
	if err != nil {
		return false, false, err
	}

	got := argon2.IDKey(h.peppered(password), salt, p.time, p.memory, p.threads, p.keyLen)

	// ConstantTimeCompare: comparar com == vaza, pelo tempo, quantos bytes
	// iniciais casaram.
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return false, false, nil
	}
	return true, p.outdated(), nil
}

// VerifyDummy gasta o mesmo tempo de CPU de um Verify real. Usado no login
// quando o e-mail nao existe: sem isso, a diferenca de latencia entre "e-mail
// inexistente" e "senha errada" entrega quais contas existem.
func (h *Hasher) VerifyDummy(password string) {
	_, _, _ = h.Verify(password, h.dummyHash)
}

// peppered concatena o pepper a senha. Ordem fixa: senha + pepper.
func (h *Hasher) peppered(password string) []byte {
	out := make([]byte, 0, len(password)+len(h.pepper))
	out = append(out, password...)
	out = append(out, h.pepper...)
	return out
}

// Tetos de sanidade para o que vem do hash armazenado. Sem eles, um valor
// absurdo no banco viraria uma alocacao gigante — e a conversao de tamanho para
// uint32 nao teria limite provavel.
const (
	maxSaltLen = 64
	maxKeyLen  = 64
)

// params sao os parametros lidos de um hash armazenado.
type params struct {
	memory  uint32
	time    uint32
	threads uint8
	saltLen uint32
	keyLen  uint32
}

// outdated diz se estes parametros divergem dos atuais.
func (p params) outdated() bool {
	return p.memory != argon2Memory ||
		p.time != argon2Time ||
		p.threads != argon2Threads ||
		p.saltLen != argon2SaltLen ||
		p.keyLen != argon2KeyLen
}

// decodeHash interpreta `$argon2id$v=19$m=...,t=...,p=...$<salt>$<hash>`.
func decodeHash(encoded string) (p params, salt, key []byte, err error) {
	parts := strings.Split(encoded, "$")
	// ["", "argon2id", "v=19", "m=..,t=..,p=..", salt, hash]
	if len(parts) != 6 || parts[0] != "" {
		return p, nil, nil, fmt.Errorf("%w: esperava 5 campos separados por $", ErrInvalidHash)
	}
	if parts[1] != "argon2id" {
		return p, nil, nil, fmt.Errorf("%w: algoritmo %q nao suportado", ErrInvalidHash, parts[1])
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return p, nil, nil, fmt.Errorf("%w: versao ilegivel", ErrInvalidHash)
	}
	if version != argon2.Version {
		return p, nil, nil, fmt.Errorf("%w: versao %d, esperava %d", ErrInvalidHash, version, argon2.Version)
	}

	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return p, nil, nil, fmt.Errorf("%w: parametros ilegiveis", ErrInvalidHash)
	}
	if p.memory == 0 || p.time == 0 || p.threads == 0 {
		return p, nil, nil, fmt.Errorf("%w: parametros zerados", ErrInvalidHash)
	}

	salt, err = base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return p, nil, nil, fmt.Errorf("%w: salt nao e base64", ErrInvalidHash)
	}
	key, err = base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return p, nil, nil, fmt.Errorf("%w: hash nao e base64", ErrInvalidHash)
	}
	if len(salt) == 0 || len(salt) > maxSaltLen {
		return p, nil, nil, fmt.Errorf("%w: salt com %d bytes (limite %d)",
			ErrInvalidHash, len(salt), maxSaltLen)
	}
	if len(key) == 0 || len(key) > maxKeyLen {
		return p, nil, nil, fmt.Errorf("%w: hash com %d bytes (limite %d)",
			ErrInvalidHash, len(key), maxKeyLen)
	}
	// As duas conversoes sao seguras: os `if` acima acabaram de garantir
	// 1 <= len <= 64. O gosec (G115) nao acompanha esse limite e reclama de
	// qualquer int -> uint32, por isso a supressao pontual.
	p.saltLen = uint32(len(salt)) //nolint:gosec // limitado a maxSaltLen logo acima
	p.keyLen = uint32(len(key))   //nolint:gosec // limitado a maxKeyLen logo acima

	return p, salt, key, nil
}
