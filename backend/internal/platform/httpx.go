package platform

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rs/zerolog"

	"planograma/backend/internal/domain/derr"
)

// Codigos de erro expostos no campo `error` da resposta. O cliente decide
// comportamento por este codigo, nunca pela mensagem.
const (
	CodeValidation      = "validation_error"
	CodeUnauthorized    = "unauthorized"
	CodeForbidden       = "forbidden"
	CodeNotFound        = "not_found"
	CodeConflict        = "conflict"
	CodeUnprocessable   = "unprocessable_entity"
	CodeTooManyReqs     = "too_many_requests"
	CodePayloadTooLarge = "payload_too_large"
	CodeServerError     = "server_error"
	CodeInternalDetail  = "erro interno"
)

// ErrorBody e o corpo de toda resposta de erro da API.
type ErrorBody struct {
	Error     string        `json:"error"`
	Message   string        `json:"message"`
	RequestID string        `json:"request_id,omitempty"`
	Details   []derr.Detail `json:"details,omitempty"`
}

// WriteJSON serializa payload como JSON com o status dado. status 204 nao leva
// corpo.
func WriteJSON(w http.ResponseWriter, r *http.Request, status int, payload any) {
	if status == http.StatusNoContent || payload == nil {
		w.WriteHeader(status)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(payload); err != nil {
		// O status ja foi enviado; nao ha como corrigir a resposta. Registra
		// para nao virar um 200 truncado silencioso.
		zerolog.Ctx(r.Context()).Error().Err(err).Msg("falha ao serializar resposta json")
	}
}

// WriteError e o *unico* ponto de traducao de erro de dominio para HTTP.
//
//	derr.Validation      -> 400 validation_error
//	derr.Unauthenticated -> 401 unauthorized
//	derr.Forbidden       -> 403 forbidden
//	derr.NotFound        -> 404 not_found
//	derr.Conflict        -> 409 conflict
//	derr.Unprocessable   -> 422 unprocessable_entity
//	derr.TooManyRequests -> 429 too_many_requests
//	derr.PayloadTooLarge -> 413 payload_too_large
//	qualquer outro       -> 500 server_error
//
// O campo derr.Error.Code, quando preenchido, substitui o codigo padrao (por
// exemplo `invalid_credentials` no 401 de login). O status continua vindo do
// Kind, e o override e ignorado em 5xx.
//
// O 500 nunca vaza detalhe interno: a causa vai para o log, correlacionada pelo
// request_id que tambem volta no corpo.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	ctx := r.Context()
	requestID := RequestID(ctx)
	log := zerolog.Ctx(ctx)

	status, code, message, details := classify(err)

	if status >= http.StatusInternalServerError {
		log.Error().Err(err).Str("request_id", requestID).Msg("erro interno na requisicao")
	} else {
		log.Debug().Err(err).Int("status", status).Msg("erro de cliente na requisicao")
	}

	WriteJSON(w, r, status, ErrorBody{
		Error:     code,
		Message:   message,
		RequestID: requestID,
		Details:   details,
	})
}

// classify traduz o erro sem nunca inspecionar err.Error() como string.
func classify(err error) (status int, code, message string, details []derr.Detail) {
	status, code, message, details = classifyKind(err)

	// O codigo especifico do dominio (ex.: invalid_credentials) sobrescreve o
	// padrao do Kind, mas nunca em 5xx: um 500 nao descreve o que aconteceu.
	if status < http.StatusInternalServerError {
		var de *derr.Error
		if errors.As(err, &de) && de.Code != "" {
			code = de.Code
		}
	}
	return status, code, message, details
}

func classifyKind(err error) (status int, code, message string, details []derr.Detail) {
	var de *derr.Error
	if !errors.As(err, &de) {
		return http.StatusInternalServerError, CodeServerError, CodeInternalDetail, nil
	}

	switch de.Kind {
	case derr.KindValidation:
		return http.StatusBadRequest, CodeValidation, de.Msg, de.Details
	case derr.KindUnauthenticated:
		return http.StatusUnauthorized, CodeUnauthorized, de.Msg, de.Details
	case derr.KindForbidden:
		return http.StatusForbidden, CodeForbidden, de.Msg, de.Details
	case derr.KindNotFound:
		return http.StatusNotFound, CodeNotFound, de.Msg, de.Details
	case derr.KindConflict:
		return http.StatusConflict, CodeConflict, de.Msg, de.Details
	case derr.KindUnprocessable:
		return http.StatusUnprocessableEntity, CodeUnprocessable, de.Msg, de.Details
	case derr.KindTooManyRequests:
		return http.StatusTooManyRequests, CodeTooManyReqs, de.Msg, de.Details
	case derr.KindPayloadTooLarge:
		return http.StatusRequestEntityTooLarge, CodePayloadTooLarge, de.Msg, de.Details
	case derr.KindInternal:
		return http.StatusInternalServerError, CodeServerError, CodeInternalDetail, nil
	default:
		return http.StatusInternalServerError, CodeServerError, CodeInternalDetail, nil
	}
}
