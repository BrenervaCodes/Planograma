package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestImageTypeFromName_IgualAoContrato(t *testing.T) {
	cases := map[string]string{
		"foto.jpg": "image/jpeg", "FOTO.JPEG": "image/jpeg", "a.Png": "image/png", "b.WebP": "image/webp",
		"c.gif": "", "png": "", "d.png.txt": "", "e.jpgx": "", "f.jpeg ": "", "": "",
	}
	for name, want := range cases {
		assert.Equal(t, want, imageTypeFromName(name), name)
	}
}

func TestDetectImageType_PelaAssinatura(t *testing.T) {
	assert.Equal(t, "image/png", detectImageType([]byte("\x89PNG\r\n\x1a\nresto")))
	assert.Equal(t, "image/jpeg", detectImageType([]byte{0xff, 0xd8, 0xff}))
	assert.Equal(t, "image/webp", detectImageType([]byte("RIFF\x00\x00\x00\x00WEBP")))
	assert.Empty(t, detectImageType([]byte("RIFF\x00\x00\x00\x00WAVE")))
	assert.Empty(t, detectImageType([]byte("RIFF\x00\x00\x00\x00WEB")), "WebP precisa dos 12 bytes")
	assert.Empty(t, detectImageType([]byte("<svg></svg>")))
	assert.Empty(t, detectImageType(nil))
}

func TestCatalogText_ContaComoOZod(t *testing.T) {
	// zod 4.6 (package-lock) mede .max() em code points: um emoji conta um.
	assert.True(t, catalogText(strings.Repeat("😀", 120), 1, 120))
	assert.False(t, catalogText(strings.Repeat("😀", 121), 1, 120))
	assert.True(t, catalogText(strings.Repeat("é", 120), 1, 120))
	assert.False(t, catalogText("a\x00b", 0, 10), "o Postgres não grava o caractere nulo")
	assert.True(t, catalogText("", 0, 10))
	assert.False(t, catalogText("", 1, 10))
}

func TestCatalogSort_ComoLocaleCompare(t *testing.T) {
	// Mesma ordem de ['…'].sort((a, b) => a.localeCompare(b, 'pt-BR')) no navegador.
	names := []string{"Refrigerantes", "Cafés", "cafes", "Cafe", "Água", "agua", "Biscoitos", "010001", "a b"}
	catalogSort(names, func(s string) string { return s })
	assert.Equal(t, []string{"010001", "a b", "agua", "Água", "Biscoitos", "Cafe", "cafes", "Cafés", "Refrigerantes"}, names)
}

func TestCatalogRoutes_LimiteDoEnvio(t *testing.T) {
	maxBody := func(a *API) int64 {
		for _, rt := range a.catalogRoutes() {
			if rt.Method == http.MethodPost && rt.Pattern == "/api/images" {
				return rt.MaxBody
			}
		}
		t.Fatal("rota de envio ausente")
		return 0
	}
	assert.Equal(t, maxImageFileBytes+imageUploadOverhead, maxBody(&API{}))
	assert.Equal(t, int64(1<<20)+imageUploadOverhead, maxBody(&API{opts: Options{MaxUploadBytes: 1 << 20}}),
		"MAX_UPLOAD_BYTES menor que o contrato vale")
	assert.Equal(t, maxImageFileBytes+imageUploadOverhead, maxBody(&API{opts: Options{MaxUploadBytes: 50 << 20}}),
		"o arquivo de imagem nunca passa de 5 MiB")
}
