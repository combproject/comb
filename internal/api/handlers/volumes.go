package handlers

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

type volumeEntry struct {
	Name       string
	Driver     string
	Mountpoint string
	Labels     map[string]string
	Options    map[string]string
	CreatedAt  time.Time
}

var (
	volumeStore   = map[string]*volumeEntry{}
	volumesMu     sync.Mutex
	volumesLoaded bool
)

// volumeIndexPath is the on-disk index of named volumes (feature 010).
func volumeIndexPath(dataDir string) string {
	return filepath.Join(dataDir, "volumes", "index.json")
}

// restoreVolumes loads the persisted volume index into volumeStore. Best-effort:
// a missing/corrupt index is ignored. Idempotent across Handler construction.
func restoreVolumes(dataDir string, log *zap.Logger) {
	volumesMu.Lock()
	defer volumesMu.Unlock()
	if volumesLoaded || dataDir == "" {
		volumesLoaded = true
		return
	}
	volumesLoaded = true
	data, err := os.ReadFile(volumeIndexPath(dataDir))
	if err != nil {
		return
	}
	var saved map[string]*volumeEntry
	if err := json.Unmarshal(data, &saved); err != nil {
		if log != nil {
			log.Warn("parse volume index; ignoring", zap.Error(err))
		}
		return
	}
	for name, v := range saved {
		volumeStore[name] = v
	}
}

// persistVolumes writes the volume index to disk (atomic). Caller need not hold
// volumesMu; it locks internally.
func persistVolumes(dataDir string) {
	if dataDir == "" {
		return
	}
	volumesMu.Lock()
	data, err := json.MarshalIndent(volumeStore, "", "  ")
	volumesMu.Unlock()
	if err != nil {
		return
	}
	dir := filepath.Join(dataDir, "volumes")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return
	}
	tmp := volumeIndexPath(dataDir) + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return
	}
	_ = os.Rename(tmp, volumeIndexPath(dataDir))
}

func (h *Handler) ListVolumes(w http.ResponseWriter, r *http.Request) {
	var vols []map[string]interface{}
	for _, v := range volumeStore {
		vols = append(vols, volumeToJSON(v))
	}
	if vols == nil {
		vols = []map[string]interface{}{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"Volumes":  vols,
		"Warnings": []string{},
	})
}

func (h *Handler) CreateVolume(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string            `json:"Name"`
		Driver     string            `json:"Driver"`
		DriverOpts map[string]string `json:"DriverOpts"`
		Labels     map[string]string `json:"Labels"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if body.Driver == "" {
		body.Driver = "local"
	}
	name := body.Name
	if name == "" {
		name = generateID()[:16]
	}

	mountpoint := filepath.Join(h.cfg.DataDir, "volumes", name, "_data")
	if err := os.MkdirAll(mountpoint, 0755); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	vol := &volumeEntry{
		Name:       name,
		Driver:     body.Driver,
		Mountpoint: mountpoint,
		Labels:     body.Labels,
		Options:    body.DriverOpts,
		CreatedAt:  time.Now(),
	}
	volumeStore[name] = vol
	persistVolumes(h.cfg.DataDir)

	writeJSON(w, http.StatusCreated, volumeToJSON(vol))
}

func (h *Handler) InspectVolume(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	vol, ok := volumeStore[name]
	if !ok {
		writeError(w, http.StatusNotFound, errorf("volume %s not found", name))
		return
	}
	writeJSON(w, http.StatusOK, volumeToJSON(vol))
}

func (h *Handler) RemoveVolume(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	vol, ok := volumeStore[name]
	if !ok {
		writeError(w, http.StatusNotFound, errorf("volume %s not found", name))
		return
	}
	// Remove the volume data directory (but not the parent).
	os.RemoveAll(filepath.Dir(vol.Mountpoint))
	delete(volumeStore, name)
	persistVolumes(h.cfg.DataDir)
	writeNoContent(w)
}

func (h *Handler) PruneVolumes(w http.ResponseWriter, r *http.Request) {
	var deleted []string
	for name, vol := range volumeStore {
		os.RemoveAll(filepath.Dir(vol.Mountpoint))
		delete(volumeStore, name)
		deleted = append(deleted, name)
	}
	persistVolumes(h.cfg.DataDir)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"VolumesDeleted": deleted,
		"SpaceReclaimed": 0,
	})
}

// resolveMountSource maps a bind/mount source to a host path. An absolute path
// is returned unchanged (a bind mount); any other token is treated as a named
// volume and auto-created if it does not exist yet (Docker parity). Returns the
// resolved host path and the volume name ("" for binds).
func (h *Handler) resolveMountSource(source string) (string, string) {
	if source == "" || strings.HasPrefix(source, "/") {
		return source, ""
	}
	vol, ok := volumeStore[source]
	if !ok {
		mountpoint := filepath.Join(h.cfg.DataDir, "volumes", source, "_data")
		_ = os.MkdirAll(mountpoint, 0755)
		vol = &volumeEntry{
			Name:       source,
			Driver:     "local",
			Mountpoint: mountpoint,
			CreatedAt:  time.Now(),
		}
		volumeStore[source] = vol
		persistVolumes(h.cfg.DataDir)
	}
	return vol.Mountpoint, vol.Name
}

func volumeToJSON(v *volumeEntry) map[string]interface{} {
	labels := v.Labels
	if labels == nil {
		labels = map[string]string{}
	}
	options := v.Options
	if options == nil {
		options = map[string]string{}
	}
	return map[string]interface{}{
		"CreatedAt":  v.CreatedAt.Format(time.RFC3339),
		"Driver":     v.Driver,
		"Labels":     labels,
		"Mountpoint": v.Mountpoint,
		"Name":       v.Name,
		"Options":    options,
		"Scope":      "local",
	}
}
