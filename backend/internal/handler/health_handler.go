package handler

import (
	"context"
	"net/http"

	"github.com/rs/zerolog"

	"planograma/backend/internal/platform"
)

// Pinger verifica uma dependencia. Recebido como funcao para o handler nao
// importar gorm.
type Pinger func(ctx context.Context) error

// BuildInfo e o que GET /api/version devolve. De proposito nao expoe versao do
// Go nem do sistema: e informacao que so ajuda quem esta fazendo fingerprint.
type BuildInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	// CommitDate vem de `vcs.time`, que e a data do commit — nao a do build.
	CommitDate string `json:"commit_date,omitempty"`
}

// HealthHandler responde os tres endpoints operacionais.
type HealthHandler struct {
	ping  Pinger
	build BuildInfo
}

func NewHealthHandler(ping Pinger, build BuildInfo) *HealthHandler {
	return &HealthHandler{ping: ping, build: build}
}

// Health e liveness: 200 enquanto o processo responde. Nao toca dependencia de
// proposito — se o health caisse junto com o banco, um orquestrador reiniciaria
// a API por um problema que nao esta nela.
func (h *HealthHandler) Health(w http.ResponseWriter, r *http.Request) {
	platform.WriteJSON(w, r, http.StatusOK, map[string]string{"status": "ok"})
}

// Ready e readiness: SELECT 1 no banco. Banco fora -> 503, e o processo continua
// vivo.
func (h *HealthHandler) Ready(w http.ResponseWriter, r *http.Request) {
	if err := h.ping(r.Context()); err != nil {
		zerolog.Ctx(r.Context()).Warn().Err(err).Msg("readiness falhou")
		platform.WriteJSON(w, r, http.StatusServiceUnavailable, map[string]string{
			"status":   "unavailable",
			"database": "down",
		})
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, map[string]string{
		"status":   "ok",
		"database": "up",
	})
}

// Version devolve a identificacao do build.
func (h *HealthHandler) Version(w http.ResponseWriter, r *http.Request) {
	platform.WriteJSON(w, r, http.StatusOK, h.build)
}
