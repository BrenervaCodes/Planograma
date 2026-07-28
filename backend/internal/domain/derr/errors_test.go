package derr_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"planograma/backend/internal/domain/derr"
)

func TestIs_ComparaPorKind(t *testing.T) {
	err := derr.NotFound("loja nao encontrada")

	assert.True(t, errors.Is(err, derr.ErrNotFound))
	assert.False(t, errors.Is(err, derr.ErrConflict))
	assert.False(t, errors.Is(err, derr.ErrValidation))
}

func TestIs_AtravessaEnvelopamento(t *testing.T) {
	err := fmt.Errorf("service: %w", fmt.Errorf("repository: %w", derr.Conflict("em uso")))

	assert.True(t, errors.Is(err, derr.ErrConflict))
	assert.Equal(t, derr.KindConflict, derr.KindOf(err))
}

func TestAs_ExtraiDetails(t *testing.T) {
	original := derr.Validation("dados invalidos",
		derr.Detail{Field: "email", Code: "required"},
		derr.Detail{Field: "password", Code: "min", Message: "minimo 12 caracteres"},
	)
	wrapped := fmt.Errorf("handler: %w", original)

	var target *derr.Error
	require.True(t, errors.As(wrapped, &target))
	assert.Equal(t, derr.KindValidation, target.Kind)
	require.Len(t, target.Details, 2)
	assert.Equal(t, "email", target.Details[0].Field)
}

func TestKindOf_ErroCruEInterno(t *testing.T) {
	assert.Equal(t, derr.KindInternal, derr.KindOf(errors.New("erro de driver")))
	assert.Equal(t, derr.KindInternal, derr.KindOf(fmt.Errorf("envolvido: %w", errors.New("x"))))
}

func TestWithCause_PreservaKindEExpoeCausa(t *testing.T) {
	cause := errors.New("violacao de unique constraint")
	err := derr.Conflict("email ja cadastrado").WithCause(cause)

	assert.True(t, errors.Is(err, derr.ErrConflict))
	assert.True(t, errors.Is(err, cause), "a causa deve ficar acessivel para o log")
	assert.Contains(t, err.Error(), "violacao de unique constraint")
}

// O zero value de Error e KindInternal: um erro construido sem Kind explicito
// vira 500, nunca um 200 ou um 4xx silencioso.
func TestZeroValue_EInterno(t *testing.T) {
	var err derr.Error
	assert.Equal(t, derr.KindInternal, err.Kind)
	assert.Equal(t, "internal", err.Kind.String())
}

func TestInternal_MensagemEhSoParaLog(t *testing.T) {
	err := derr.Internal("falha ao abrir conexao", errors.New("connection refused"))

	assert.Equal(t, derr.KindInternal, derr.KindOf(err))
	assert.Contains(t, err.Error(), "connection refused")
}
