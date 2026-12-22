package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rs/zerolog"

	"planograma/backend/internal/domain/derr"
)

// Códigos padrão por tipo de erro. Seguem o contrato do frontend
// (docs/API_CONTRACTS.md): maiúsculas, estáveis, e o cliente lê `error.code`.
// Um erro de domínio pode trocar o código pelo seu próprio (ver PublicError e
// derr.Error.Code).
const (
	CodeValidation      = "VALIDATION_ERROR"
	CodeUnauthorized    = "UNAUTHENTICATED"
	CodeForbidden       = "FORBIDDEN"
	CodeNotFound        = "NOT_FOUND"
	CodeConflict        = "CONFLICT"
	CodeUnprocessable   = "UNPROCESSABLE"
	CodeTooManyReqs     = "RATE_LIMITED"
	CodePayloadTooLarge = "PAYLOAD_TOO_LARGE"
	CodeServerError     = "INTERNAL_ERROR"
	CodeClientClosed    = "CLIENT_CLOSED_REQUEST"

	// StatusClientClosedRequest é o 499 do nginx: o cliente desistiu da
	// requisição (o navegador cancela consultas ao trocar de tela). Ninguém lê
	// a resposta; o status existe para o log e as métricas não contarem 500.
	StatusClientClosedRequest = 499

	// MessageInternal é a única mensagem de um 5xx: o detalhe fica no log.
	MessageInternal = "O serviço não conseguiu concluir a solicitação. Tente novamente."
)

// ErrorBody é o envelope de erro: `{ "error": { "code", "message" } }`.
type ErrorBody struct {
	Error ErrorPayload `json:"error"`
}

// ErrorPayload é o conteúdo do envelope. `requestId` e `details` são extras
// opcionais que o frontend ignora, úteis para suporte e para os testes.
type ErrorPayload struct {
	Code      string        `json:"code"`
	Message   string        `json:"message"`
	RequestID string        `json:"requestId,omitempty"`
	Details   []derr.Detail `json:"details,omitempty"`
}

// PublicError é um erro que já sabe o status, o código e a mensagem que o
// cliente deve ver. Os handlers da API (internal/app) usam este caminho; o
// derr continua servindo os middlewares de infraestrutura.
type PublicError interface {
	error
	HTTPStatus() int
	ErrorCode() string
	PublicMessage() string
}

// WriteJSON serializa payload com o status dado. 204 (ou payload nil) não tem
// corpo.
func WriteJSON(w http.ResponseWriter, r *http.Request, status int, payload any) {
	if status == http.StatusNoContent || payload == nil {
		w.WriteHeader(status)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(payload); err != nil {
		zerolog.Ctx(r.Context()).Error().Err(err).Msg("falha ao serializar resposta json")
	}
}

// WriteError traduz err para o envelope de erro. 5xx nunca expõe a causa:
// o cliente recebe MessageInternal, e o erro completo vai para o log com o
// request_id.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	ctx := r.Context()
	requestID := RequestID(ctx)
	log := zerolog.Ctx(ctx)

	if errors.Is(err, context.Canceled) {
		log.Debug().Err(err).Msg("requisicao cancelada pelo cliente")
		WriteJSON(w, r, StatusClientClosedRequest, ErrorBody{Error: ErrorPayload{
			Code:      CodeClientClosed,
			Message:   "A requisição foi cancelada.",
			RequestID: requestID,
		}})
		return
	}

	status, code, message, details := classify(err)

	if status >= http.StatusInternalServerError {
		log.Error().Err(err).Str("request_id", requestID).Msg("erro interno na requisicao")
	} else {
		log.Debug().Err(err).Int("status", status).Msg("erro de cliente na requisicao")
	}

	WriteJSON(w, r, status, ErrorBody{Error: ErrorPayload{
		Code:      code,
		Message:   message,
		RequestID: requestID,
		Details:   details,
	}})
}

// classify traduz o erro sem nunca inspecionar err.Error() como string.
func classify(err error) (status int, code, message string, details []derr.Detail) {
	var public PublicError
	if errors.As(err, &public) {
		status = public.HTTPStatus()
		if status >= http.StatusInternalServerError {
			return status, CodeServerError, MessageInternal, nil
		}
		return status, public.ErrorCode(), public.PublicMessage(), nil
	}

	status, code, message, details = classifyKind(err)

	// O código específico do domínio sobrescreve o padrão do Kind, mas nunca em
	// 5xx: um 500 não descreve o que aconteceu.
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
		return http.StatusInternalServerError, CodeServerError, MessageInternal, nil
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
		return http.StatusInternalServerError, CodeServerError, MessageInternal, nil
	default:
		return http.StatusInternalServerError, CodeServerError, MessageInternal, nil
	}
}
