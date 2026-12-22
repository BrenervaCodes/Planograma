package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// Toda rota mutante de empresa declara permissão, salvo as justificadas em
// permissionExempt. A tabela de rotas existe para isto ser teste, e não promessa
// de revisão.
func TestRoutes_MutacaoDeEmpresaExigePermissao(t *testing.T) {
	a := &API{}
	for _, rt := range a.Routes() {
		key := rt.Method + " " + rt.Pattern
		mutating := rt.Method != http.MethodGet && rt.Method != http.MethodHead
		switch rt.Access {
		case AccessCompany:
			if mutating && len(rt.Perms) == 0 {
				_, exempt := permissionExempt[key]
				assert.True(t, exempt, "%s muda estado e não declara permissão", key)
			}
		case AccessPublic, AccessSession:
			if mutating {
				assert.True(t, authExempt[key] || strings.HasPrefix(rt.Pattern, "/api/_dev/"),
					"%s muda estado sem exigir empresa; só rotas de autenticação podem", key)
			}
		}
	}
}

func TestRoutes_SemDuplicadas(t *testing.T) {
	seen := map[string]bool{}
	for _, rt := range (&API{}).Routes() {
		key := rt.Method + " " + rt.Pattern
		assert.False(t, seen[key], "rota duplicada: %s", key)
		seen[key] = true
		assert.True(t, strings.HasPrefix(rt.Pattern, "/api/"), "rota fora de /api: %s", key)
	}
}

func TestNormalize_IgualAoMock(t *testing.T) {
	assert.Equal(t, "cafes", normalize("Cafés"))
	assert.Equal(t, "higiene pessoal", normalize("HIGIENE Pessoal"))
	assert.Equal(t, "acai com guarana", normalize("Açaí com Guaraná"))
}

func TestPageParams_PadraoELimite(t *testing.T) {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/stores?page=0&pageSize=500", nil)
	assert.Equal(t, PageParams{Page: 1, PageSize: 100}, pageParams(r))
	r = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/stores?page=3&pageSize=x", nil)
	assert.Equal(t, PageParams{Page: 3, PageSize: 10}, pageParams(r))
}

func TestTOTP_VetorDaRFC6238(t *testing.T) {
	// RFC 6238, apêndice B: segredo ASCII "12345678901234567890", T = 59 s.
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	code, err := TOTPCode(secret, timeUnix(59))
	assert.NoError(t, err)
	assert.Equal(t, "287082", code)
	assert.True(t, verifyTOTP(secret, "287082", timeUnix(59+30)), "aceita um passo de atraso")
	assert.False(t, verifyTOTP(secret, "287082", timeUnix(59+120)))
}

func TestDefaultModules_IgualAoMotor(t *testing.T) {
	modules := DefaultModules("eq", Dimensions{Width: 1000, Height: 2100, Depth: 520}, 6)
	if assert.Len(t, modules, 1) && assert.Len(t, modules[0].Shelves, 6) {
		// interval = 210000 / 7 = 30000 ticks: elevações de 300 em 300 mm; a espessura
		// (interval/5 = 6000 ticks) é limitada a 2500 ticks = 25 mm.
		assert.Equal(t, 300.0, modules[0].Shelves[0].Elevation)
		assert.Equal(t, 1800.0, modules[0].Shelves[5].Elevation)
		assert.Equal(t, 25.0, modules[0].Shelves[0].Thickness)
		assert.Equal(t, "eq-shelf-1", modules[0].Shelves[0].ID)
	}
}

func TestDemoGTIN_DigitoVerificador(t *testing.T) {
	// O mesmo valor que o mock gera para o produto 101 (Cola original 350 ml).
	assert.Equal(t, "2000000001012", demoGTIN(101))
}

func timeUnix(seconds int64) time.Time { return time.Unix(seconds, 0) }
