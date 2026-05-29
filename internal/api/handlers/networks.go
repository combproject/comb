package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/combproject/comb/internal/events"
	"github.com/combproject/comb/internal/runtime"
	"github.com/go-chi/chi/v5"
)

func (h *Handler) ListNetworks(w http.ResponseWriter, r *http.Request) {
	nets, err := h.rt.ListNetworks(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	result := make([]map[string]interface{}, 0, len(nets))
	for i := range nets {
		result = append(result, networkToJSON(&nets[i]))
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) CreateNetwork(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string            `json:"Name"`
		Driver     string            `json:"Driver"`
		Internal   bool              `json:"Internal"`
		Attachable bool              `json:"Attachable"`
		Options    map[string]string `json:"Options"`
		Labels     map[string]string `json:"Labels"`
		IPAM       struct {
			Config []struct {
				Subnet  string `json:"Subnet"`
				Gateway string `json:"Gateway"`
			} `json:"Config"`
		} `json:"IPAM"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	req := runtime.CreateNetworkRequest{
		Name:       body.Name,
		Driver:     body.Driver,
		Internal:   body.Internal,
		Attachable: body.Attachable,
		Options:    body.Options,
		Labels:     body.Labels,
	}
	if len(body.IPAM.Config) > 0 {
		req.Subnet = body.IPAM.Config[0].Subnet
		req.Gateway = body.IPAM.Config[0].Gateway
	}

	id, err := h.rt.CreateNetwork(r.Context(), req)
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			writeError(w, http.StatusConflict, err)
		} else {
			writeError(w, http.StatusInternalServerError, err)
		}
		return
	}
	h.bus.Publish(events.Event{Type: events.TypeNetwork, Action: events.ActionCreate, ID: id})
	writeJSON(w, http.StatusCreated, map[string]interface{}{"Id": id, "Warning": ""})
}

func (h *Handler) InspectNetwork(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	net, err := h.rt.InspectNetwork(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, networkToJSON(net))
}

func (h *Handler) RemoveNetwork(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.rt.RemoveNetwork(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, err)
		} else {
			writeError(w, http.StatusForbidden, err)
		}
		return
	}
	h.bus.Publish(events.Event{Type: events.TypeNetwork, Action: events.ActionDestroy, ID: id})
	writeNoContent(w)
}

func (h *Handler) ConnectNetwork(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		Container      string `json:"Container"`
		EndpointConfig struct {
			IPAMConfig struct {
				IPv4Address string `json:"IPv4Address"`
			} `json:"IPAMConfig"`
		} `json:"EndpointConfig"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Container == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("Container is required"))
		return
	}
	if err := h.rt.ConnectNetwork(r.Context(), id, body.Container, body.EndpointConfig.IPAMConfig.IPv4Address); err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, err)
		} else {
			writeError(w, http.StatusInternalServerError, err)
		}
		return
	}
	writeNoContent(w)
}

func (h *Handler) DisconnectNetwork(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		Container string `json:"Container"`
		Force     bool   `json:"Force"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Container == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("Container is required"))
		return
	}
	if err := h.rt.DisconnectNetwork(r.Context(), id, body.Container, body.Force); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeNoContent(w)
}

func (h *Handler) PruneNetworks(w http.ResponseWriter, r *http.Request) {
	nets, err := h.rt.ListNetworks(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	deleted := []string{}
	for i := range nets {
		n := &nets[i]
		// Only user-defined bridge networks with no attached containers are pruned.
		if n.Name == "bridge" || n.Driver == "host" || n.Driver == "null" {
			continue
		}
		if len(n.Containers) > 0 {
			continue
		}
		if h.rt.RemoveNetwork(r.Context(), n.ID) == nil {
			deleted = append(deleted, n.Name)
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"NetworksDeleted": deleted})
}

func networkToJSON(n *runtime.NetworkSummary) map[string]interface{} {
	ipamConfig := []interface{}{}
	if n.Subnet != "" {
		ipamConfig = append(ipamConfig, map[string]interface{}{
			"Subnet":  n.Subnet,
			"Gateway": n.Gateway,
		})
	}
	containers := map[string]interface{}{}
	for cid, c := range n.Containers {
		containers[cid] = map[string]interface{}{
			"Name":        c.Name,
			"EndpointID":  c.EndpointID,
			"MacAddress":  c.MacAddress,
			"IPv4Address": c.IPv4Address,
			"IPv6Address": "",
		}
	}
	created := n.Created
	if created.IsZero() {
		created = time.Unix(0, 0).UTC()
	}
	return map[string]interface{}{
		"Name":       n.Name,
		"Id":         n.ID,
		"Created":    created.Format(time.RFC3339Nano),
		"Scope":      orDefault(n.Scope, "local"),
		"Driver":     n.Driver,
		"EnableIPv6": false,
		"IPAM": map[string]interface{}{
			"Driver":  "default",
			"Options": map[string]string{},
			"Config":  ipamConfig,
		},
		"Internal":   n.Internal,
		"Attachable": n.Attachable,
		"Ingress":    false,
		"ConfigFrom": map[string]string{"Network": ""},
		"ConfigOnly": false,
		"Containers": containers,
		"Options":    orMap(n.Options),
		"Labels":     orMap(n.Labels),
	}
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func orMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
