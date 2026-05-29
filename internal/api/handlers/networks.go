package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Network storage is in the network manager (Phase 1: local in-memory).
// For now these handlers use a simple in-memory map as a stub.

type networkEntry struct {
	ID         string
	Name       string
	Driver     string
	Scope      string
	IPAM       map[string]interface{}
	Options    map[string]string
	Labels     map[string]string
	Internal   bool
	Attachable bool
}

var networks = map[string]*networkEntry{
	"bridge": {
		ID:     "bridge",
		Name:   "bridge",
		Driver: "bridge",
		Scope:  "local",
	},
	"host": {
		ID:     "host",
		Name:   "host",
		Driver: "host",
		Scope:  "local",
	},
	"none": {
		ID:     "none",
		Name:   "none",
		Driver: "null",
		Scope:  "local",
	},
}

func (h *Handler) ListNetworks(w http.ResponseWriter, r *http.Request) {
	var result []map[string]interface{}
	for _, n := range networks {
		result = append(result, networkToJSON(n))
	}
	if result == nil {
		result = []map[string]interface{}{}
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) CreateNetwork(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string                 `json:"Name"`
		Driver     string                 `json:"Driver"`
		Scope      string                 `json:"Scope"`
		Internal   bool                   `json:"Internal"`
		Attachable bool                   `json:"Attachable"`
		Options    map[string]string      `json:"Options"`
		Labels     map[string]string      `json:"Labels"`
		IPAM       map[string]interface{} `json:"IPAM"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if body.Driver == "" {
		body.Driver = "bridge"
	}
	id := generateID()[:12]
	net := &networkEntry{
		ID:         id,
		Name:       body.Name,
		Driver:     body.Driver,
		Scope:      "local",
		IPAM:       body.IPAM,
		Options:    body.Options,
		Labels:     body.Labels,
		Internal:   body.Internal,
		Attachable: body.Attachable,
	}
	networks[id] = net
	networks[body.Name] = net

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"Id":      id,
		"Warning": "",
	})
}

func (h *Handler) InspectNetwork(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	net, ok := networks[id]
	if !ok {
		writeError(w, http.StatusNotFound, errorf("network %s not found", id))
		return
	}
	writeJSON(w, http.StatusOK, networkToJSON(net))
}

func (h *Handler) RemoveNetwork(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, ok := networks[id]; !ok {
		writeError(w, http.StatusNotFound, errorf("network %s not found", id))
		return
	}
	// Find and remove all entries pointing to this network
	for k, v := range networks {
		if v.ID == id {
			delete(networks, k)
		}
	}
	writeNoContent(w)
}

func (h *Handler) ConnectNetwork(w http.ResponseWriter, r *http.Request) {
	writeNoContent(w)
}

func (h *Handler) DisconnectNetwork(w http.ResponseWriter, r *http.Request) {
	writeNoContent(w)
}

func (h *Handler) PruneNetworks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"NetworksDeleted": []string{},
	})
}

func networkToJSON(n *networkEntry) map[string]interface{} {
	ipam := n.IPAM
	if ipam == nil {
		ipam = map[string]interface{}{
			"Driver":  "default",
			"Options": map[string]string{},
			"Config":  []interface{}{},
		}
	}
	return map[string]interface{}{
		"Name":       n.Name,
		"Id":         n.ID,
		"Created":    "0001-01-01T00:00:00Z",
		"Scope":      n.Scope,
		"Driver":     n.Driver,
		"EnableIPv6": false,
		"IPAM":       ipam,
		"Internal":   n.Internal,
		"Attachable": n.Attachable,
		"Ingress":    false,
		"ConfigFrom": map[string]string{"Network": ""},
		"ConfigOnly": false,
		"Containers": map[string]interface{}{},
		"Options":    n.Options,
		"Labels":     n.Labels,
	}
}

func errorf(format string, args ...interface{}) error {
	return &simpleError{msg: sprintf(format, args...)}
}

type simpleError struct{ msg string }

func (e *simpleError) Error() string { return e.msg }

func sprintf(format string, args ...interface{}) string {
	if len(args) == 0 {
		return format
	}
	result := ""
	i := 0
	for _, c := range format {
		if c == '%' && i < len(args) {
			result += formatArg(args[i])
			i++
		} else if c != '%' || i >= len(args) {
			result += string(c)
		}
	}
	return result
}

func formatArg(v interface{}) string {
	switch x := v.(type) {
	case string:
		return x
	case int:
		return itoa(x)
	default:
		return "?"
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	if neg {
		digits = "-" + digits
	}
	return digits
}
