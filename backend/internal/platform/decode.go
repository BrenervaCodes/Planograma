package platform

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"planograma/backend/internal/domain/derr"
)

// DecodeJSON le o corpo da requisicao como JSON estrito.
//
// DisallowUnknownFields: campo desconhecido e erro, nao silencio. Um typo no
// front (`e_mail`) sem isso viraria "campo vazio" e a mensagem de erro apontaria
// para o lugar errado.
func DecodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return derr.Validation("corpo da requisicao vazio")
	}

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return decodeError(err)
	}

	// Um segundo objeto depois do primeiro e ambiguidade: rejeitamos em vez de
	// ignorar em silencio.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return derr.Validation("o corpo deve conter um unico objeto json")
	}
	return nil
}

func decodeError(err error) error {
	// O corte do MaxBytesReader (middleware.BodyLimit) tem que virar 413, nao um
	// 400 que faz parecer que o json estava malformado.
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return (&derr.Error{
			Kind: derr.KindPayloadTooLarge,
			Msg:  "corpo da requisicao maior que o limite",
			Details: []derr.Detail{{
				Field: "body",
				Code:  "too_large",
				Count: tooLarge.Limit,
			}},
		}).WithCause(err)
	}

	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		return derr.Validation("json malformado", derr.Detail{
			Field: "body", Code: "malformed_json",
		}).WithCause(err)
	}

	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		return derr.Validation("tipo invalido no corpo", derr.Detail{
			Field: typeErr.Field,
			Code:  "invalid_type",
		}).WithCause(err)
	}

	if errors.Is(err, io.EOF) {
		return derr.Validation("corpo da requisicao vazio").WithCause(err)
	}

	// Inclui campo desconhecido, que o encoding/json so reporta como erro comum.
	return derr.Validation("corpo da requisicao invalido").WithCause(err)
}
