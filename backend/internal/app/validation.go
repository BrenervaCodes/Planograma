package app

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
)

// Validação compartilhada pelos módulos. Os mocks validam com zod e com o motor
// TypeScript; para responder igual, as regras de texto seguem o JavaScript.

// jsSpace diz se r é removido por String.prototype.trim: WhiteSpace e
// LineTerminator do ECMAScript. Diferente de unicode.IsSpace: inclui U+FEFF e
// não inclui U+0085.
func jsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00A0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// jsTrim é String.prototype.trim (e o .trim() do zod).
func jsTrim(value string) string { return strings.TrimFunc(value, jsSpace) }

// textLength mede o texto como os limites .min()/.max() do zod 4 (a versão do
// package-lock): em code points. É também como o Postgres conta VARCHAR(n).
func textLength(value string) int { return utf8.RuneCountInString(value) }

// jsLength é String.length: unidades UTF-16 (caracteres fora do plano básico
// contam dois). Só para os portes do motor, que comparam `.length` direto.
func jsLength(value string) int {
	n := 0
	for _, r := range value {
		if utf16.RuneLen(r) == 2 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

var gtinPattern = regexp.MustCompile(`^\d{8}$|^\d{12,14}$`)

// validGTIN reproduz o gtin de src/contracts/catalog-validation.ts: 8, 12, 13
// ou 14 dígitos, com o dígito verificador do GS1.
func validGTIN(code string) bool {
	if !gtinPattern.MatchString(code) {
		return false
	}
	check := int(code[len(code)-1] - '0')
	total := 0
	for i, position := len(code)-2, 0; i >= 0; i, position = i-1, position+1 {
		weight := 1
		if position%2 == 0 {
			weight = 3
		}
		total += int(code[i]-'0') * weight
	}
	return (10-total%10)%10 == check
}

// uniqueViolation diz se err é violação de unicidade (23505). Com constraint
// vazio, vale qualquer índice único; senão, só o nomeado.
func uniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && (constraint == "" || pgErr.ConstraintName == constraint)
}
