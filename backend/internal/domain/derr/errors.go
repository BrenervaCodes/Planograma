// Package derr define os erros de dominio da aplicacao.
//
// Regra central: nenhum lugar do codigo compara `err.Error()` com string para
// decidir comportamento. A classificacao vive no campo Kind, e a traducao para
// HTTP acontece em um unico ponto (platform.WriteError).
package derr

import (
	"errors"
	"fmt"
)

// Kind classifica um erro de dominio. Cada Kind mapeia para exatamente um
// status HTTP em platform.WriteError.
type Kind int

const (
	// KindInternal e o zero value de proposito: um Error sem Kind explicito e
	// tratado como falha interna (500), nunca como erro de cliente.
	KindInternal Kind = iota
	KindValidation
	KindUnauthenticated
	KindForbidden
	KindNotFound
	KindConflict
	KindUnprocessable
)

func (k Kind) String() string {
	switch k {
	case KindValidation:
		return "validation"
	case KindUnauthenticated:
		return "unauthenticated"
	case KindForbidden:
		return "forbidden"
	case KindNotFound:
		return "not_found"
	case KindConflict:
		return "conflict"
	case KindUnprocessable:
		return "unprocessable"
	case KindInternal:
		return "internal"
	default:
		return "internal"
	}
}

// Detail descreve um problema pontual, normalmente ligado a um campo da
// requisicao. Vai no corpo da resposta em `details`.
type Detail struct {
	Field   string `json:"field,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
	// Count e usado por conflitos de dependencia ("3 planogramas usam esta loja").
	Count int64 `json:"count,omitempty"`
}

// Error e o erro de dominio. Msg e seguro para o cliente em todos os Kind
// exceto KindInternal, cuja mensagem fica so no log.
type Error struct {
	Kind    Kind
	Msg     string
	Details []Detail

	// cause e a causa original. Nunca vai para a resposta HTTP.
	cause error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Kind, e.Msg, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.Kind, e.Msg)
}

func (e *Error) Unwrap() error { return e.cause }

// Is compara por Kind, para que errors.Is(err, derr.ErrNotFound) funcione com
// qualquer instancia daquele Kind, inclusive envolvida por fmt.Errorf("%w").
func (e *Error) Is(target error) bool {
	var t *Error
	if !errors.As(target, &t) {
		return false
	}
	return e.Kind == t.Kind
}

// WithCause anexa a causa original, preservando o Kind. A causa aparece no log,
// nunca na resposta.
func (e *Error) WithCause(cause error) *Error {
	e.cause = cause
	return e
}

// Sentinelas para uso com errors.Is. Nao carregam mensagem.
var (
	ErrValidation      = &Error{Kind: KindValidation}
	ErrUnauthenticated = &Error{Kind: KindUnauthenticated}
	ErrForbidden       = &Error{Kind: KindForbidden}
	ErrNotFound        = &Error{Kind: KindNotFound}
	ErrConflict        = &Error{Kind: KindConflict}
	ErrUnprocessable   = &Error{Kind: KindUnprocessable}
	ErrInternal        = &Error{Kind: KindInternal}
)

func Validation(msg string, details ...Detail) *Error {
	return &Error{Kind: KindValidation, Msg: msg, Details: details}
}

func Unauthenticated(msg string) *Error {
	return &Error{Kind: KindUnauthenticated, Msg: msg}
}

func Forbidden(msg string) *Error {
	return &Error{Kind: KindForbidden, Msg: msg}
}

func NotFound(msg string) *Error {
	return &Error{Kind: KindNotFound, Msg: msg}
}

func Conflict(msg string, details ...Detail) *Error {
	return &Error{Kind: KindConflict, Msg: msg, Details: details}
}

func Unprocessable(msg string, details ...Detail) *Error {
	return &Error{Kind: KindUnprocessable, Msg: msg, Details: details}
}

// Internal cria um erro que o cliente vera como 500 generico. msg e cause vao
// para o log, correlacionados pelo request_id.
func Internal(msg string, cause error) *Error {
	return &Error{Kind: KindInternal, Msg: msg, cause: cause}
}

// KindOf extrai o Kind de qualquer erro. Erros que nao sao *Error (um erro de
// driver, por exemplo) contam como KindInternal.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return KindInternal
}
