package handlers

import (
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"github.com/combproject/comb/internal/build"
	"github.com/combproject/comb/internal/store"
)

// ─── Swarm ───────────────────────────────────────────────────────────────────

func (h *Handler) SwarmInspect(w http.ResponseWriter, r *http.Request) {
	if h.cl != nil {
		st := h.cl.Store().FSM().State()
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ID":                     h.cl.NodeID(),
			"Version":                map[string]interface{}{"Index": 1},
			"CreatedAt":              time.Now().UTC().Format(time.RFC3339Nano),
			"UpdatedAt":              time.Now().UTC().Format(time.RFC3339Nano),
			"Spec":                   map[string]interface{}{},
			"TLSInfo":                map[string]interface{}{},
			"RootRotationInProgress": false,
			"DataPathPort":           4789,
			"DefaultAddrPool":        []string{},
			"SubnetSize":             24,
			"JoinTokens": map[string]interface{}{
				"Worker":  "",
				"Manager": h.cl.NodeID(),
			},
			"Managers": len(st.Nodes),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ID":                     "",
		"Version":                map[string]interface{}{"Index": 0},
		"CreatedAt":              "0001-01-01T00:00:00Z",
		"UpdatedAt":              "0001-01-01T00:00:00Z",
		"Spec":                   map[string]interface{}{},
		"TLSInfo":                map[string]interface{}{},
		"RootRotationInProgress": false,
		"DataPathPort":           4789,
		"DefaultAddrPool":        []string{},
		"SubnetSize":             24,
		"JoinTokens":             map[string]interface{}{"Worker": "", "Manager": ""},
	})
}

func (h *Handler) SwarmInit(w http.ResponseWriter, r *http.Request) {
	if h.cl != nil {
		writeJSON(w, http.StatusOK, h.cl.NodeID())
		return
	}
	writeJSON(w, http.StatusOK, "comb-node-id")
}

func (h *Handler) SwarmJoin(w http.ResponseWriter, r *http.Request) {
	writeNoContent(w)
}

func (h *Handler) SwarmLeave(w http.ResponseWriter, r *http.Request) {
	writeNoContent(w)
}

// ─── Nodes ───────────────────────────────────────────────────────────────────

func (h *Handler) ListNodes(w http.ResponseWriter, r *http.Request) {
	if h.cl != nil {
		nodes := h.cl.Store().ListNodes()
		out := make([]interface{}, 0, len(nodes))
		for _, n := range nodes {
			out = append(out, nodeToDocker(n))
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	writeJSON(w, http.StatusOK, []interface{}{})
}

func (h *Handler) InspectNode(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if h.cl != nil {
		if n, ok := h.cl.Store().GetNode(id); ok {
			writeJSON(w, http.StatusOK, nodeToDocker(n))
			return
		}
	}
	writeError(w, http.StatusNotFound, errorf("node not found"))
}

func (h *Handler) UpdateNode(w http.ResponseWriter, r *http.Request) {
	writeNoContent(w)
}

func (h *Handler) DeleteNode(w http.ResponseWriter, r *http.Request) {
	writeNoContent(w)
}

func nodeToDocker(n *store.NodeSpec) map[string]interface{} {
	state := "ready"
	if n.State == store.NodeStateDown {
		state = "down"
	} else if n.State == store.NodeStateDraining {
		state = "drain"
	}
	return map[string]interface{}{
		"ID":        n.ID,
		"Version":   map[string]interface{}{"Index": 1},
		"CreatedAt": n.UpdatedAt.Format(time.RFC3339Nano),
		"UpdatedAt": n.UpdatedAt.Format(time.RFC3339Nano),
		"Spec": map[string]interface{}{
			"Name":         n.Hostname,
			"Labels":       n.Labels,
			"Role":         "manager",
			"Availability": state,
		},
		"Description": map[string]interface{}{
			"Hostname":  n.Hostname,
			"Platform":  map[string]interface{}{"Architecture": "x86_64", "OS": "linux"},
			"Resources": map[string]interface{}{"NanoCPUs": 0, "MemoryBytes": 0},
			"Engine":    map[string]interface{}{"EngineVersion": "24.0.0"},
		},
		"Status": map[string]interface{}{
			"State":   state,
			"Message": "",
			"Addr":    n.APIAddr,
		},
		"ManagerStatus": map[string]interface{}{
			"Addr":         n.APIAddr,
			"Leader":       true,
			"Reachability": "reachable",
		},
	}
}

// ─── Services ────────────────────────────────────────────────────────────────

func (h *Handler) ListServices(w http.ResponseWriter, r *http.Request) {
	if h.cl != nil {
		svcs := h.cl.Store().ListServices()
		out := make([]interface{}, 0, len(svcs))
		for _, s := range svcs {
			tasks := h.cl.Store().TasksForService(s.ID)
			out = append(out, serviceToDocker(s, tasks))
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	writeJSON(w, http.StatusOK, []interface{}{})
}

func (h *Handler) CreateService(w http.ResponseWriter, r *http.Request) {
	if h.cl == nil {
		writeError(w, http.StatusNotImplemented, errorf("cluster mode not enabled"))
		return
	}

	var body struct {
		Name         string `json:"Name"`
		TaskTemplate struct {
			ContainerSpec struct {
				Image   string   `json:"Image"`
				Env     []string `json:"Env"`
				Command []string `json:"Command"`
			} `json:"ContainerSpec"`
		} `json:"TaskTemplate"`
		Mode struct {
			Replicated *struct {
				Replicas uint64 `json:"Replicas"`
			} `json:"Replicated"`
			Global *struct{} `json:"Global"`
		} `json:"Mode"`
		Labels      map[string]string `json:"Labels"`
		Constraints []string          `json:"Constraints"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	svc := &store.ServiceSpec{
		ID:          newID(),
		Name:        body.Name,
		Image:       body.TaskTemplate.ContainerSpec.Image,
		Env:         body.TaskTemplate.ContainerSpec.Env,
		Command:     body.TaskTemplate.ContainerSpec.Command,
		Labels:      body.Labels,
		Constraints: body.Constraints,
		Mode:        store.ServiceModeReplicated,
		Replicas:    1,
	}
	if body.Mode.Replicated != nil {
		svc.Replicas = body.Mode.Replicated.Replicas
	} else if body.Mode.Global != nil {
		svc.Mode = store.ServiceModeGlobal
		svc.Replicas = uint64(len(h.cl.Store().ListNodes()))
	}

	if err := h.cl.Store().UpsertService(svc); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	if err := h.cl.PlaceService(r.Context(), svc); err != nil {
		h.log.Warn("service placement failed", zap.Error(err))
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{"ID": svc.ID})
}

func (h *Handler) InspectService(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if h.cl != nil {
		if s, ok := h.cl.Store().GetService(id); ok {
			tasks := h.cl.Store().TasksForService(id)
			writeJSON(w, http.StatusOK, serviceToDocker(s, tasks))
			return
		}
	}
	writeError(w, http.StatusNotFound, errorf("service not found"))
}

func (h *Handler) UpdateService(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, errorf("service not found"))
}

func (h *Handler) DeleteService(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if h.cl != nil {
		h.cl.Store().RemoveService(id) //nolint:errcheck
	}
	writeNoContent(w)
}

func (h *Handler) ServiceLogs(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, errorf("service not found"))
}

func serviceToDocker(s *store.ServiceSpec, tasks []*store.TaskPlacement) map[string]interface{} {
	running := 0
	for _, t := range tasks {
		if t.State == store.TaskStateRunning {
			running++
		}
	}
	return map[string]interface{}{
		"ID":        s.ID,
		"Version":   map[string]interface{}{"Index": 1},
		"CreatedAt": s.CreatedAt.Format(time.RFC3339Nano),
		"UpdatedAt": s.UpdatedAt.Format(time.RFC3339Nano),
		"Spec": map[string]interface{}{
			"Name":   s.Name,
			"Labels": s.Labels,
			"TaskTemplate": map[string]interface{}{
				"ContainerSpec": map[string]interface{}{
					"Image":   s.Image,
					"Env":     s.Env,
					"Command": s.Command,
				},
			},
			"Mode": map[string]interface{}{
				"Replicated": map[string]interface{}{
					"Replicas": s.Replicas,
				},
			},
		},
		"ServiceStatus": map[string]interface{}{
			"RunningTasks":   running,
			"DesiredTasks":   s.Replicas,
			"CompletedTasks": 0,
		},
	}
}

// ─── Tasks ───────────────────────────────────────────────────────────────────

func (h *Handler) ListTasks(w http.ResponseWriter, r *http.Request) {
	if h.cl != nil {
		tasks := h.cl.Store().ListTasks()
		out := make([]interface{}, 0, len(tasks))
		for _, t := range tasks {
			out = append(out, taskToDocker(t))
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	writeJSON(w, http.StatusOK, []interface{}{})
}

func (h *Handler) InspectTask(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if h.cl != nil {
		if t, ok := h.cl.Store().GetTask(id); ok {
			writeJSON(w, http.StatusOK, taskToDocker(t))
			return
		}
	}
	writeError(w, http.StatusNotFound, errorf("task not found"))
}

func taskToDocker(t *store.TaskPlacement) map[string]interface{} {
	status := string(t.State)
	return map[string]interface{}{
		"ID":        t.ID,
		"Version":   map[string]interface{}{"Index": 1},
		"CreatedAt": t.CreatedAt.Format(time.RFC3339Nano),
		"UpdatedAt": t.UpdatedAt.Format(time.RFC3339Nano),
		"Spec": map[string]interface{}{
			"ContainerSpec": map[string]interface{}{},
		},
		"ServiceID": t.ServiceID,
		"Slot":      t.Slot,
		"NodeID":    t.NodeID,
		"Status": map[string]interface{}{
			"Timestamp": t.UpdatedAt.Format(time.RFC3339Nano),
			"State":     status,
			"Message":   t.Error,
			"ContainerStatus": map[string]interface{}{
				"ContainerID": t.ContainerID,
			},
		},
		"DesiredState": "running",
	}
}

// ─── Secrets / Configs (stubs) ───────────────────────────────────────────────

func (h *Handler) ListSecrets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, []interface{}{})
}
func (h *Handler) CreateSecret(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotImplemented, errorf("cluster mode not enabled"))
}
func (h *Handler) InspectSecret(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, errorf("secret not found"))
}
func (h *Handler) UpdateSecret(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, errorf("secret not found"))
}
func (h *Handler) DeleteSecret(w http.ResponseWriter, r *http.Request) { writeNoContent(w) }
func (h *Handler) ListConfigs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, []interface{}{})
}
func (h *Handler) CreateConfig(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotImplemented, errorf("cluster mode not enabled"))
}
func (h *Handler) InspectConfig(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, errorf("config not found"))
}
func (h *Handler) UpdateConfig(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, errorf("config not found"))
}
func (h *Handler) DeleteConfig(w http.ResponseWriter, r *http.Request) { writeNoContent(w) }

// ─── Build ───────────────────────────────────────────────────────────────────

func (h *Handler) Build(w http.ResponseWriter, r *http.Request) {
	if h.builder == nil {
		writeError(w, http.StatusServiceUnavailable, errorf("build worker not ready"))
		return
	}

	q := r.URL.Query()

	tags := q["t"]
	if len(tags) == 0 {
		tags = q["tag"]
	}

	buildArgs := map[string]string{}
	if ba := q.Get("buildargs"); ba != "" {
		for k, vs := range q {
			if strings.HasPrefix(k, "build-arg:") {
				buildArgs[strings.TrimPrefix(k, "build-arg:")] = vs[0]
			}
		}
	}

	opts := build.Options{
		Tags:       tags,
		Dockerfile: q.Get("dockerfile"),
		Target:     q.Get("target"),
		BuildArgs:  buildArgs,
		NoCache:    q.Get("nocache") == "1" || q.Get("nocache") == "true",
		Platform:   q.Get("platform"),
	}

	ctxDir, err := build.UnpackContext(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("unpack context: %w", err))
		return
	}
	defer os.RemoveAll(ctxDir)
	opts.ContextDir = ctxDir

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	flusher, canFlush := w.(http.Flusher)

	fw := &flushWriter{w: w, f: flusher, canFlush: canFlush}
	if err := h.builder.Build(r.Context(), opts, fw); err != nil {
		b, _ := json.Marshal(map[string]interface{}{
			"errorDetail": map[string]string{"message": err.Error()},
			"error":       err.Error(),
		})
		fmt.Fprintf(w, "%s\n", b)
	}
}

type flushWriter struct {
	w        http.ResponseWriter
	f        http.Flusher
	canFlush bool
}

func (fw *flushWriter) Write(p []byte) (int, error) {
	n, err := fw.w.Write(p)
	if fw.canFlush {
		fw.f.Flush()
	}
	return n, err
}

func (h *Handler) BuildPrune(w http.ResponseWriter, r *http.Request) {
	if h.builder == nil {
		// No embedded builder: nothing to prune (Docker-shaped empty result).
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"CachesDeleted":  []string{},
			"SpaceReclaimed": 0,
		})
		return
	}

	q := r.URL.Query()
	all := q.Get("all") == "1" || strings.EqualFold(q.Get("all"), "true")

	// keep-storage (legacy) and reserved-space both cap retained cache bytes.
	var reserved int64
	if v := parseInt64(q.Get("keep-storage")); v > 0 {
		reserved = v
	}
	if v := parseInt64(q.Get("reserved-space")); v > 0 {
		reserved = v
	}

	// filters={"until":["24h"]} → keepDuration.
	var keep time.Duration
	if f := q.Get("filters"); f != "" {
		var filters map[string][]string
		if json.Unmarshal([]byte(f), &filters) == nil {
			if until, ok := filters["until"]; ok && len(until) > 0 {
				if d, err := time.ParseDuration(until[0]); err == nil {
					keep = d
				}
			}
		}
	}

	res, err := h.builder.Prune(r.Context(), all, keep, reserved)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"CachesDeleted":  res.CachesDeleted,
		"SpaceReclaimed": res.SpaceReclaimed,
	})
}

// parseInt64 parses a base-10 int64, returning 0 on error/empty.
func parseInt64(s string) int64 {
	if s == "" {
		return 0
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// newID generates a random 32-char hex identifier for services/tasks.
func newID() string {
	b := make([]byte, 16)
	crand.Read(b) //nolint:errcheck
	return hex.EncodeToString(b)
}
