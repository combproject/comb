package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/combproject/comb/internal/build"
	"github.com/combproject/comb/internal/cluster"
	"github.com/combproject/comb/internal/config"
	"github.com/combproject/comb/internal/events"
	"github.com/combproject/comb/internal/runtime"
	"go.uber.org/zap"
)

// Handler holds all dependencies for API handlers.
type Handler struct {
	cfg     *config.Config
	rt      runtime.Runtime
	bus     *events.Bus
	builder *build.Builder   // nil if not yet initialized
	cl      *cluster.Cluster // nil if cluster not enabled
	log     *zap.Logger
}

func New(cfg *config.Config, rt runtime.Runtime, bus *events.Bus, log *zap.Logger) *Handler {
	// Restore persisted named volumes (feature 010).
	restoreVolumes(cfg.DataDir, log)
	return &Handler{cfg: cfg, rt: rt, bus: bus, log: log}
}

// SetBuilder attaches the BuildKit worker after it's been initialized.
func (h *Handler) SetBuilder(b *build.Builder) { h.builder = b }

// SetCluster attaches the Hive cluster layer after it's been initialized.
func (h *Handler) SetCluster(c *cluster.Cluster) { h.cl = c }

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"message": err.Error()})
}

func writeNoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}
