package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/combproject/comb/internal/events"
	"github.com/go-chi/chi/v5"
)

func (h *Handler) ListImages(w http.ResponseWriter, r *http.Request) {
	imgs, err := h.rt.ListImages(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	var result []map[string]interface{}
	for _, img := range imgs {
		result = append(result, map[string]interface{}{
			"Id":          img.ID,
			"ParentId":    "",
			"RepoTags":    img.RepoTags,
			"RepoDigests": img.RepoDigests,
			"Created":     img.Created.Unix(),
			"Size":        img.Size,
			"VirtualSize": img.VirtualSize,
			"SharedSize":  int64(-1),
			"Labels":      img.Labels,
			"Containers":  -1,
		})
	}
	if result == nil {
		result = []map[string]interface{}{}
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) CreateImage(w http.ResponseWriter, r *http.Request) {
	// docker pull
	fromImage := r.URL.Query().Get("fromImage")
	tag := r.URL.Query().Get("tag")
	ref := fromImage
	// Docker clients send the tag separately; append it unless fromImage already
	// carries a tag or digest. (PullImage also normalizes as a safety net.)
	if tag != "" && !strings.ContainsAny(fromImage, "@") && !hasTag(fromImage) {
		ref = fromImage + ":" + tag
	}
	if ref == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("fromImage required"))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)

	pr, pw := io.Pipe()
	go func() {
		err := h.rt.PullImage(r.Context(), ref, pw)
		pw.CloseWithError(err)
	}()
	defer pr.Close()

	if _, err := io.Copy(w, pr); err != nil {
		// Surface a Docker-shaped error frame so clients detect pull failures
		// instead of seeing a silently-truncated stream.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error":       err.Error(),
			"errorDetail": map[string]string{"message": err.Error()},
		})
		if flusher != nil {
			flusher.Flush()
		}
		return
	}
	if flusher != nil {
		flusher.Flush()
	}
	h.bus.Publish(events.Event{Type: events.TypeImage, Action: events.ActionPull, ID: ref})
}

// hasTag reports whether ref's final path segment already has a ":tag".
func hasTag(ref string) bool {
	slash := strings.LastIndex(ref, "/")
	return strings.Contains(ref[slash+1:], ":")
}

func (h *Handler) InspectImage(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	img, err := h.rt.InspectImage(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"Id":           img.ID,
		"RepoTags":     img.RepoTags,
		"RepoDigests":  img.RepoDigests,
		"Created":      img.Created.Format("2006-01-02T15:04:05.999999999Z07:00"),
		"Size":         img.Size,
		"VirtualSize":  img.VirtualSize,
		"Author":       "",
		"Comment":      "",
		"Os":           "linux",
		"Architecture": img.Architecture,
		"Labels":       img.Labels,
		"Parent":       "",
		"Config": map[string]interface{}{
			"Labels": img.Labels,
		},
		"GraphDriver": map[string]interface{}{
			"Name": "overlay2",
			"Data": map[string]string{},
		},
		"RootFS": map[string]interface{}{
			"Type":   "layers",
			"Layers": []string{},
		},
		"Metadata": map[string]interface{}{
			"LastTagTime": img.Created.Format("2006-01-02T15:04:05.999999999Z07:00"),
		},
	})
}

func (h *Handler) ImageHistory(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	history, err := h.rt.ImageHistory(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	var result []map[string]interface{}
	for _, item := range history {
		result = append(result, map[string]interface{}{
			"Id":        item.ID,
			"Created":   item.Created,
			"CreatedBy": item.CreatedBy,
			"Tags":      item.Tags,
			"Size":      item.Size,
			"Comment":   item.Comment,
		})
	}
	if result == nil {
		result = []map[string]interface{}{}
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) PushImage(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	tag := r.URL.Query().Get("tag")
	if tag != "" {
		name = name + ":" + tag
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	pr, pw := io.Pipe()
	go func() {
		pw.CloseWithError(h.rt.PushImage(r.Context(), name, pw))
	}()
	defer pr.Close()
	io.Copy(w, pr)
}

func (h *Handler) TagImage(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	repo := r.URL.Query().Get("repo")
	tag := r.URL.Query().Get("tag")
	target := repo
	if tag != "" {
		target = repo + ":" + tag
	}
	if err := h.rt.TagImage(r.Context(), name, target); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	h.bus.Publish(events.Event{Type: events.TypeImage, Action: events.ActionTag, ID: target})
	w.WriteHeader(http.StatusCreated)
}

func (h *Handler) RemoveImage(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	force := r.URL.Query().Get("force") == "1" || r.URL.Query().Get("force") == "true"
	noprune := r.URL.Query().Get("noprune") == "1" || r.URL.Query().Get("noprune") == "true"
	if err := h.rt.RemoveImage(r.Context(), name, force, !noprune); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	h.bus.Publish(events.Event{Type: events.TypeImage, Action: events.ActionDelete, ID: name})
	writeJSON(w, http.StatusOK, []map[string]interface{}{
		{"Untagged": name},
	})
}

func (h *Handler) LoadImage(w http.ResponseWriter, r *http.Request) {
	if err := h.rt.LoadImage(r.Context(), r.Body, w); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
}

func (h *Handler) SearchImages(w http.ResponseWriter, r *http.Request) {
	term := r.URL.Query().Get("term")
	if term == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("term is required"))
		return
	}
	limit := 25
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			limit = n
		}
	}
	results, err := h.rt.SearchImages(r.Context(), term, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]map[string]interface{}, 0, len(results))
	for _, x := range results {
		out = append(out, map[string]interface{}{
			"name":         x.Name,
			"description":  x.Description,
			"is_official":  x.IsOfficial,
			"is_automated": x.IsAutomated,
			"star_count":   x.StarCount,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) PruneImages(w http.ResponseWriter, r *http.Request) {
	deleted, freed, err := h.rt.PruneImages(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	var imgDeleted []map[string]interface{}
	for _, id := range deleted {
		imgDeleted = append(imgDeleted, map[string]interface{}{"Deleted": id})
	}
	if imgDeleted == nil {
		imgDeleted = []map[string]interface{}{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ImagesDeleted":  imgDeleted,
		"SpaceReclaimed": freed,
	})
}

func (h *Handler) SaveImages(w http.ResponseWriter, r *http.Request) {
	names := r.URL.Query()["names"]
	if len(names) == 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("names parameter required"))
		return
	}
	w.Header().Set("Content-Type", "application/x-tar")
	w.WriteHeader(http.StatusOK)
	h.rt.SaveImage(r.Context(), names, w)
}

func (h *Handler) SaveImage(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	w.Header().Set("Content-Type", "application/x-tar")
	w.WriteHeader(http.StatusOK)
	h.rt.SaveImage(r.Context(), []string{name}, w)
}

func (h *Handler) CommitContainer(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	container := q.Get("container")
	if container == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("container is required"))
		return
	}
	ref := q.Get("repo")
	if ref != "" && q.Get("tag") != "" {
		ref = ref + ":" + q.Get("tag")
	}
	id, err := h.rt.CommitContainer(r.Context(), container, ref, q.Get("comment"), q.Get("author"))
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, err)
		} else {
			writeError(w, http.StatusInternalServerError, err)
		}
		return
	}
	h.bus.Publish(events.Event{Type: events.TypeImage, Action: events.ActionCommit, ID: id})
	writeJSON(w, http.StatusCreated, map[string]string{"Id": id})
}

func (h *Handler) DistributionInspect(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	info, err := h.rt.DistributionInspect(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	platforms := make([]map[string]interface{}, 0, len(info.Platforms))
	for _, p := range info.Platforms {
		platforms = append(platforms, map[string]interface{}{
			"architecture": p.Architecture,
			"os":           p.OS,
			"variant":      p.Variant,
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"Descriptor": map[string]interface{}{
			"mediaType": info.Descriptor.MediaType,
			"digest":    info.Descriptor.Digest,
			"size":      info.Descriptor.Size,
		},
		"Platforms": platforms,
	})
}

func (h *Handler) ListPlugins(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, []interface{}{})
}

var _ = json.Marshal
