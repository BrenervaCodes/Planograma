package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// Leitor de CSV da importação de produtos. Porta fiel de
// src/mocks/imports/csv.ts: mesmas regras de aspas, quebras de linha, números de
// linha e mensagens, que a interface exibe como vieram.

// csvUploadLimit é o limite do arquivo (csvUploadLimit em
// src/contracts/imports.ts).
const csvUploadLimit = 5 * 1024 * 1024

// csvOptions é o CsvOptions do contrato.
type csvOptions struct {
	Delimiter string `json:"delimiter"`
	Decimal   string `json:"decimal"`
	Encoding  string `json:"encoding"`
}

// valid reproduz o optionsSchema do mock: valores exatos, sem aparar.
func (o csvOptions) valid() bool {
	return (o.Delimiter == ";" || o.Delimiter == ",") &&
		(o.Decimal == "," || o.Decimal == ".") &&
		(o.Encoding == "utf-8" || o.Encoding == "windows-1252")
}

// csvSample é o CsvSample do contrato: o registro e a linha do arquivo onde ele
// começa (um campo entre aspas pode ocupar várias linhas).
type csvSample struct {
	Line  int      `json:"line"`
	Cells []string `json:"cells"`
}

// csvFormatError é o CsvFormatError do mock: um erro estrutural que impede o
// envio e chega ao cliente como 422 INVALID_CSV, com a mensagem.
type csvFormatError struct{ message string }

func (e *csvFormatError) Error() string { return e.message }

func csvFail(format string, args ...any) error {
	return &csvFormatError{message: fmt.Sprintf(format, args...)}
}

// decodeCSVText reproduz `new TextDecoder(encoding, { fatal: true })`: em UTF-8,
// bytes inválidos recusam o arquivo e o BOM inicial é descartado; em
// Windows-1252 todo byte tem caractere e o BOM não é tratado.
func decodeCSVText(data []byte, encoding string) (string, error) {
	if encoding == "windows-1252" {
		var text strings.Builder
		text.Grow(len(data))
		for _, b := range data {
			r := charmap.Windows1252.DecodeByte(b)
			if r == utf8.RuneError {
				// Os cinco bytes sem caractere (0x81, 0x8D, 0x8F, 0x90 e 0x9D):
				// o decodificador do navegador (WHATWG) devolve o controle C1 de
				// mesmo número; o x/text devolveria U+FFFD.
				r = rune(b)
			}
			text.WriteRune(r)
		}
		return text.String(), nil
	}
	if !utf8.Valid(data) {
		return "", csvFail("Não foi possível ler o arquivo com a codificação selecionada.")
	}
	return strings.TrimPrefix(string(data), "\ufeff"), nil
}

type csvState int

const (
	csvPlain csvState = iota
	csvQuoted
	csvClosed
)

// readCSV lê o arquivo e devolve as colunas do cabeçalho (aparadas) e os
// registros seguintes. Registros vazios são ignorados.
func readCSV(data []byte, options csvOptions) ([]string, []csvSample, error) {
	text, err := decodeCSVText(data, options.Encoding)
	if err != nil {
		return nil, nil, err
	}
	delimiter, _ := utf8.DecodeRuneInString(options.Delimiter)

	var records []csvSample
	line, start := 1, 1
	state := csvPlain
	var cells []string
	var value strings.Builder

	addCell := func() {
		cells = append(cells, value.String())
		value.Reset()
		state = csvPlain
	}
	addRecord := func() {
		addCell()
		if len(cells) > 1 || importTrim(cells[0]) != "" {
			records = append(records, csvSample{Line: start, Cells: cells})
		}
		cells = nil
		start = line + 1
	}

	chars := []rune(text)
	for index := 0; index < len(chars); index++ {
		char := chars[index]
		newline := char == '\r' || char == '\n'
		if char == '\r' && index+1 < len(chars) && chars[index+1] == '\n' {
			index++
		}

		switch {
		case state == csvQuoted:
			switch {
			case char == '"' && index+1 < len(chars) && chars[index+1] == '"':
				value.WriteRune('"')
				index++
			case char == '"':
				state = csvClosed
			case newline:
				value.WriteRune('\n')
			default:
				value.WriteRune(char)
			}
		case newline:
			addRecord()
		case char == delimiter:
			addCell()
		case state == csvClosed:
			if char != ' ' && char != '\t' {
				return nil, nil, csvFail("Caractere após o fechamento das aspas na linha %d.", line)
			}
		case char == '"':
			if value.Len() > 0 {
				return nil, nil, csvFail("Aspas inesperadas na linha %d.", line)
			}
			state = csvQuoted
		default:
			value.WriteRune(char)
		}

		if newline {
			line++
		}
	}

	if state == csvQuoted {
		return nil, nil, csvFail("Campo entre aspas sem fechamento na linha %d.", start)
	}
	addRecord()

	if len(records) == 0 || len(records[0].Cells) < 2 || importBlankCells(records[0].Cells) {
		return nil, nil, csvFail("O cabeçalho precisa ter colunas separadas pelo delimitador escolhido.")
	}
	if len(records) == 1 {
		return nil, nil, csvFail("O CSV precisa conter ao menos uma linha de produto além do cabeçalho.")
	}
	header := records[0].Cells
	columns := make([]string, len(header))
	for i, cell := range header {
		columns[i] = importTrim(cell)
	}
	return columns, records[1:], nil
}

func importBlankCells(cells []string) bool {
	for _, cell := range cells {
		if importTrim(cell) != "" {
			return false
		}
	}
	return true
}

// importTrim é o String.prototype.trim do JavaScript. Difere de strings.TrimSpace
// em dois pontos: remove o BOM (U+FEFF) e preserva U+0085.
func importTrim(value string) string {
	return strings.TrimFunc(value, importSpace)
}

func importSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// importTextLength mede o texto como os limites de tamanho do zod (versão 4.6
// do package-lock): em code points, não em unidades UTF-16 (o `length` do
// JavaScript).
func importTextLength(value string) int {
	return utf8.RuneCountInString(value)
}
