package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/combproject/comb/internal/events"
)

// Events streams Docker-compatible events over SSE.
func (h *Handler) Events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("streaming not supported"))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Transfer-Encoding", "chunked")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	id, ch := h.bus.Subscribe()
	defer h.bus.Unsubscribe(id)

	for {
		select {
		case <-r.Context().Done():
			return
		case e, ok := <-ch:
			if !ok {
				return
			}
			msg := dockerEvent(e)
			data, err := json.Marshal(msg)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "%s\n", data)
			flusher.Flush()
		}
	}
}

func dockerEvent(e events.Event) map[string]interface{} {
	return map[string]interface{}{
		"Type":   string(e.Type),
		"Action": string(e.Action),
		"Actor": map[string]interface{}{
			"ID":         e.ID,
			"Attributes": e.Attrs,
		},
		"scope":      "local",
		"time":       e.Time.Unix(),
		"timeNano":   e.Time.UnixNano(),
		"time_human": e.Time.Format(time.RFC3339),
	}
}
