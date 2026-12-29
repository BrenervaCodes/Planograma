package app

import (
	"errors"
	"fmt"
	"net/http"

	"planograma/backend/internal/domain/derr"
)

// Error é o erro de negócio que chega ao cliente como
// `{ "error": { "code", "message" } }`. A mensagem é exibida pela interface:
// escreva em português, com acentuação, no mesmo tom dos mocks.
type Error struct {
	Status  int
	Code    string
	Message string
	cause   error
}

// Fail cria um erro de negócio.
func Fail(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%d %s: %s: %v", e.Status, e.Code, e.Message, e.cause)
	}
	return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message)
}

func (e *Error) Unwrap() error         { return e.cause }
func (e *Error) HTTPStatus() int       { return e.Status }
func (e *Error) ErrorCode() string     { return e.Code }
func (e *Error) PublicMessage() string { return e.Message }

// WithCause anexa a causa (vai para o log, nunca para o cliente).
func (e *Error) WithCause(err error) *Error {
	clone := *e
	clone.cause = err
	return &clone
}

// Erros comuns a vários módulos.
func errUnauthenticated() *Error {
	return Fail(http.StatusUnauthorized, "UNAUTHENTICATED", "Entre na sua conta para continuar.")
}

func errForbidden() *Error {
	return Fail(http.StatusForbidden, "FORBIDDEN", "Você não tem permissão para acessar este recurso.")
}

func errNotFound(code, message string) *Error {
	return Fail(http.StatusNotFound, code, message)
}

func errInvalid(code, message string) *Error {
	return Fail(http.StatusUnprocessableEntity, code, message)
}

func errConflict(code, message string) *Error {
	return Fail(http.StatusConflict, code, message)
}

// invalidBody traduz a falha de leitura do corpo. Corpo acima do limite continua
// 413; qualquer outra falha (JSON malformado, tipo errado) vira o 422 do módulo,
// como no mock, que responde o mesmo código para corpo ilegível e corpo inválido.
func invalidBody(err error, code, message string) error {
	var de *derr.Error
	if errors.As(err, &de) && de.Kind == derr.KindPayloadTooLarge {
		return err
	}
	return errInvalid(code, message).WithCause(err)
}

// internal embrulha uma falha inesperada (banco, disco). O cliente recebe a
// mensagem genérica de 500; a causa vai para o log.
func internal(op string, err error) error {
	return derr.Internal(op, err)
}
