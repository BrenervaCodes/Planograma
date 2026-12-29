//go:build integration

package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// O reset dos testes e2e recria a demonstração e apaga os arquivos das imagens
// enviadas; sem isso, cada teste deixaria arquivos órfãos no disco.
func TestResetDemo_RecriaOsDadosEApagaOsArquivos(t *testing.T) {
	ta := newTestAPI(t)
	c := ta.login(t, "mariana@demo.prateleira.test")
	c.mustUpload("Foto", "foto.png", testPNG)
	var page Page[Store]
	require.Equal(t, http.StatusCreated, statusOf(c.do(http.MethodPost, "/api/stores", map[string]any{
		"code": "HZ-NOVA", "name": "Horizonte Nova", "banner": "Horizonte", "region": "Capital",
		"city": "São Paulo", "state": "SP", "format": "Supermercado", "salesArea": 700,
		"owner": "Mariana Costa", "active": true, "notes": "",
	})))
	require.NotEmpty(t, ta.storedFiles(t))

	require.NoError(t, ta.ResetDemo(t.Context()))

	assert.Empty(t, ta.storedFiles(t), "arquivos das imagens apagados")
	assert.Zero(t, ta.count(t, "SELECT count(*) FROM images"))
	// A sessão anterior não existe mais; um login novo enxerga a demonstração original.
	status, _ := c.do(http.MethodGet, "/api/stores", nil)
	assert.Equal(t, http.StatusUnauthorized, status)
	c = ta.login(t, "mariana@demo.prateleira.test")
	require.Equal(t, http.StatusOK, c.doJSON(http.MethodGet, "/api/stores?pageSize=1", nil, &page))
	assert.EqualValues(t, 24, page.Total)
}
