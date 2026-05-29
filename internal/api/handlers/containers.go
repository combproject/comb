package handlers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/combproject/comb/internal/events"
	"github.com/combproject/comb/internal/runtime"
	"github.com/combproject/comb/pkg/hijack"
	"github.com/combproject/comb/pkg/streamio"
	"github.com/combproject/comb/pkg/wsutil"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

func (h *Handler) ListContainers(w http.ResponseWriter, r *http.Request) {
	all := r.URL.Query().Get("all") == "1" || r.URL.Query().Get("all") == "true"
	ctrs, err := h.rt.ListContainers(r.Context(), all, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	var result []map[string]interface{}
	for _, c := range ctrs {
		result = append(result, containerSummary(c))
	}
	if result == nil {
		result = []map[string]interface{}{}
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) CreateContainer(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")

	var body struct {
		Hostname     string              `json:"Hostname"`
		User         string              `json:"User"`
		ExposedPorts map[string]struct{} `json:"ExposedPorts"`
		Env          []string            `json:"Env"`
		Cmd          []string            `json:"Cmd"`
		Entrypoint   interface{}         `json:"Entrypoint"`
		Image        string              `json:"Image"`
		WorkingDir   string              `json:"WorkingDir"`
		Labels       map[string]string   `json:"Labels"`
		Tty          bool                `json:"Tty"`
		OpenStdin    bool                `json:"OpenStdin"`
		HostConfig   struct {
			Binds         []string                     `json:"Binds"`
			Mounts        []mountJSON                  `json:"Mounts"`
			PortBindings  map[string][]portBindingJSON `json:"PortBindings"`
			NetworkMode   string                       `json:"NetworkMode"`
			RestartPolicy struct {
				Name              string `json:"Name"`
				MaximumRetryCount int    `json:"MaximumRetryCount"`
			} `json:"RestartPolicy"`
			Memory         int64             `json:"Memory"`
			MemorySwap     int64             `json:"MemorySwap"`
			NanoCPUs       int64             `json:"NanoCpus"`
			CPUShares      int64             `json:"CpuShares"`
			Privileged     bool              `json:"Privileged"`
			ReadonlyRootfs bool              `json:"ReadonlyRootfs"`
			CapAdd         []string          `json:"CapAdd"`
			CapDrop        []string          `json:"CapDrop"`
			Tmpfs          map[string]string `json:"Tmpfs"`
			Sysctls        map[string]string `json:"Sysctls"`
			ExtraHosts     []string          `json:"ExtraHosts"`
			DNS            []string          `json:"Dns"`
			DNSSearch      []string          `json:"DnsSearch"`
			PidMode        string            `json:"PidMode"`
			UTSMode        string            `json:"UTSMode"`
			IpcMode        string            `json:"IpcMode"`
			PidsLimit      *int64            `json:"PidsLimit"`
		} `json:"HostConfig"`
		NetworkingConfig struct {
			EndpointsConfig map[string]struct {
				IPAMConfig *struct {
					IPv4Address string `json:"IPv4Address"`
				} `json:"IPAMConfig"`
				Aliases []string `json:"Aliases"`
			} `json:"EndpointsConfig"`
		} `json:"NetworkingConfig"`
	}

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	id := generateID()
	if name == "" {
		name = generateName()
	}
	name = strings.TrimPrefix(name, "/")

	cfg := &runtime.ContainerConfig{
		ID:           id,
		Name:         name,
		Image:        body.Image,
		Cmd:          body.Cmd,
		Env:          body.Env,
		WorkingDir:   body.WorkingDir,
		User:         body.User,
		Hostname:     body.Hostname,
		Labels:       body.Labels,
		ExposedPorts: body.ExposedPorts,
		Tty:          body.Tty,
		OpenStdin:    body.OpenStdin,

		Binds:          h.resolveBinds(body.HostConfig.Binds, body.HostConfig.Mounts),
		NetworkMode:    body.HostConfig.NetworkMode,
		Privileged:     body.HostConfig.Privileged,
		ReadonlyRootfs: body.HostConfig.ReadonlyRootfs,
		CapAdd:         body.HostConfig.CapAdd,
		CapDrop:        body.HostConfig.CapDrop,
		Tmpfs:          body.HostConfig.Tmpfs,
		Sysctls:        body.HostConfig.Sysctls,
		ExtraHosts:     body.HostConfig.ExtraHosts,
		DNS:            body.HostConfig.DNS,
		DNSSearch:      body.HostConfig.DNSSearch,
		PidMode:        body.HostConfig.PidMode,
		UTSMode:        body.HostConfig.UTSMode,
		IpcMode:        body.HostConfig.IpcMode,
		Resources: runtime.Resources{
			Memory:     body.HostConfig.Memory,
			MemorySwap: body.HostConfig.MemorySwap,
			NanoCPUs:   body.HostConfig.NanoCPUs,
			CPUShares:  body.HostConfig.CPUShares,
			PidsLimit:  body.HostConfig.PidsLimit,
		},
		RestartPolicy: runtime.RestartPolicy{
			Name:              body.HostConfig.RestartPolicy.Name,
			MaximumRetryCount: body.HostConfig.RestartPolicy.MaximumRetryCount,
		},
	}

	// Parse entrypoint (can be string or []string)
	switch ep := body.Entrypoint.(type) {
	case string:
		if ep != "" {
			cfg.Entrypoint = []string{ep}
		}
	case []interface{}:
		for _, v := range ep {
			if s, ok := v.(string); ok {
				cfg.Entrypoint = append(cfg.Entrypoint, s)
			}
		}
	}

	// Port bindings
	if len(body.HostConfig.PortBindings) > 0 {
		cfg.PortBindings = make(map[string][]runtime.PortBinding)
		for k, bindings := range body.HostConfig.PortBindings {
			for _, b := range bindings {
				cfg.PortBindings[k] = append(cfg.PortBindings[k], runtime.PortBinding{
					HostIP:   b.HostIP,
					HostPort: b.HostPort,
				})
			}
		}
	}

	// Network attachments
	if len(body.NetworkingConfig.EndpointsConfig) > 0 {
		cfg.Networks = make(map[string]runtime.NetworkAttachment)
		for netName, ep := range body.NetworkingConfig.EndpointsConfig {
			na := runtime.NetworkAttachment{
				Aliases: ep.Aliases,
			}
			if ep.IPAMConfig != nil {
				na.IPAddress = ep.IPAMConfig.IPv4Address
			}
			cfg.Networks[netName] = na
		}
	}

	info, err := h.rt.CreateContainer(r.Context(), cfg)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, err)
		} else {
			writeError(w, http.StatusInternalServerError, err)
		}
		return
	}

	h.bus.Publish(events.Event{Type: events.TypeContainer, Action: events.ActionCreate, ID: info.ID})
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"Id":       info.ID,
		"Warnings": []string{},
	})
}

type portBindingJSON struct {
	HostIP   string `json:"HostIp"`
	HostPort string `json:"HostPort"`
}

type mountJSON struct {
	Type     string `json:"Type"`
	Source   string `json:"Source"`
	Target   string `json:"Target"`
	ReadOnly bool   `json:"ReadOnly"`
}

// resolveBinds turns Binds and Mounts into runtime bind entries ("src:dst[:ro]"),
// resolving named-volume sources to their host data directory (auto-creating the
// volume when needed). Bind mounts (absolute source paths) pass through.
func (h *Handler) resolveBinds(binds []string, mounts []mountJSON) []string {
	var out []string
	for _, b := range binds {
		parts := strings.SplitN(b, ":", 3)
		if len(parts) < 2 {
			out = append(out, b)
			continue
		}
		if src, _ := h.resolveMountSource(parts[0]); src != "" {
			parts[0] = src
		}
		out = append(out, strings.Join(parts, ":"))
	}
	for _, m := range mounts {
		if m.Target == "" {
			continue
		}
		var src string
		switch m.Type {
		case "volume", "":
			src, _ = h.resolveMountSource(m.Source)
		case "bind":
			src = m.Source
		default:
			continue // tmpfs and other types handled elsewhere
		}
		if src == "" {
			continue
		}
		entry := src + ":" + m.Target
		if m.ReadOnly {
			entry += ":ro"
		}
		out = append(out, entry)
	}
	return out
}

func (h *Handler) InspectContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	info, err := h.rt.InspectContainer(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, containerDetail(info))
}

func (h *Handler) TopContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	psArgs := r.URL.Query().Get("ps_args")
	titles, rows, err := h.rt.ContainerTop(r.Context(), id, psArgs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"Titles":    titles,
		"Processes": rows,
	})
}

func (h *Handler) ContainerLogs(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	q := r.URL.Query()
	opts := runtime.LogsOptions{
		ShowStdout: q.Get("stdout") == "1" || q.Get("stdout") == "true",
		ShowStderr: q.Get("stderr") == "1" || q.Get("stderr") == "true",
		Follow:     q.Get("follow") == "1" || q.Get("follow") == "true",
		Timestamps: q.Get("timestamps") == "1" || q.Get("timestamps") == "true",
		Tail:       q.Get("tail"),
		Since:      q.Get("since"),
		Until:      q.Get("until"),
	}
	if !opts.ShowStdout && !opts.ShowStderr {
		opts.ShowStdout = true
		opts.ShowStderr = true
	}
	rc, err := h.rt.Logs(r.Context(), id, opts)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", "application/vnd.docker.multiplexed-stream")
	w.WriteHeader(http.StatusOK)
	stdoutWriter := streamio.NewWriter(w, streamio.Stdout)
	io.Copy(stdoutWriter, rc)
}

func (h *Handler) ContainerChanges(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, []interface{}{})
}

func (h *Handler) ExportContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	w.Header().Set("Content-Type", "application/x-tar")
	w.WriteHeader(http.StatusOK)
	if err := h.rt.ExportContainer(r.Context(), id, w); err != nil {
		// Headers are already sent; we can only log via the error being dropped.
		h.log.Warn("container export failed", zap.String("id", id), zap.Error(err))
		return
	}
	h.bus.Publish(events.Event{Type: events.TypeContainer, Action: events.ActionExport, ID: id})
}

func (h *Handler) ContainerStats(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	stream := r.URL.Query().Get("stream") != "false"
	ch, err := h.rt.Stats(r.Context(), id, stream)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	flusher, canFlush := w.(http.Flusher)
	enc := json.NewEncoder(w)
	for s := range ch {
		enc.Encode(statsToDocker(s))
		if canFlush {
			flusher.Flush()
		}
		if !stream {
			return
		}
	}
}

func (h *Handler) ResizeContainerTTY(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	h_val, _ := strconv.ParseUint(r.URL.Query().Get("h"), 10, 32)
	w_val, _ := strconv.ParseUint(r.URL.Query().Get("w"), 10, 32)
	if err := h.rt.ResizeContainerTTY(r.Context(), id, uint(h_val), uint(w_val)); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeNoContent(w)
}

func (h *Handler) StartContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.rt.StartContainer(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, err)
		} else {
			writeError(w, http.StatusInternalServerError, err)
		}
		return
	}
	h.bus.Publish(events.Event{Type: events.TypeContainer, Action: events.ActionStart, ID: id})
	writeNoContent(w)
}

func (h *Handler) StopContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	signal := r.URL.Query().Get("signal")
	var timeout *int
	if t := r.URL.Query().Get("t"); t != "" {
		v, err := strconv.Atoi(t)
		if err == nil {
			timeout = &v
		}
	}
	if err := h.rt.StopContainer(r.Context(), id, signal, timeout); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	h.bus.Publish(events.Event{Type: events.TypeContainer, Action: events.ActionStop, ID: id})
	writeNoContent(w)
}

func (h *Handler) RestartContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var timeout *int
	if t := r.URL.Query().Get("t"); t != "" {
		v, _ := strconv.Atoi(t)
		timeout = &v
	}
	if err := h.rt.RestartContainer(r.Context(), id, timeout); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeNoContent(w)
}

func (h *Handler) KillContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	signal := r.URL.Query().Get("signal")
	if signal == "" {
		signal = "KILL"
	}
	if err := h.rt.KillContainer(r.Context(), id, signal); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	// The die event is emitted by the runtime exit watcher when the task
	// actually exits (feature 007), so it is not published here.
	writeNoContent(w)
}

func (h *Handler) UpdateContainer(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"Warnings": []string{}})
}

func (h *Handler) RenameContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	name := r.URL.Query().Get("name")
	if err := h.rt.RenameContainer(r.Context(), id, name); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeNoContent(w)
}

func (h *Handler) PauseContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.rt.PauseContainer(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeNoContent(w)
}

func (h *Handler) UnpauseContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.rt.UnpauseContainer(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeNoContent(w)
}

func (h *Handler) AttachContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	q := r.URL.Query()
	wantStdin := q.Get("stdin") == "1" || q.Get("stdin") == "true"
	stream := q.Get("stream") != "0" && q.Get("stream") != "false"
	logs := q.Get("logs") == "1" || q.Get("logs") == "true"

	tty := h.containerHasTTY(r, id)

	conn, err := hijack.Hijack(w, r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer conn.Close()

	stdout, stderr := attachWriters(conn.Bufrw, tty)
	var stdin io.Reader
	if wantStdin {
		stdin = conn.Bufrw
	}

	h.rt.AttachContainer(r.Context(), id, stdin, stdout, stderr, stream, logs)
	conn.Bufrw.Flush()
}

// AttachContainerWS streams a container's stdio over a WebSocket (feature 012).
// Per Docker, the socket carries a raw (non-multiplexed) byte stream: server →
// client is stdout/stderr, client → server is stdin.
func (h *Handler) AttachContainerWS(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	q := r.URL.Query()
	wantStdin := q.Get("stdin") == "1" || q.Get("stdin") == "true"
	stream := q.Get("stream") != "0" && q.Get("stream") != "false"
	logs := q.Get("logs") == "1" || q.Get("logs") == "true"

	conn, err := wsutil.Upgrade(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	defer conn.Close()

	var stdin io.Reader
	if wantStdin {
		stdin = conn
	}
	// Raw stream: stderr folded into the single socket (stderr writer nil).
	h.rt.AttachContainer(r.Context(), id, stdin, conn, nil, stream, logs)
}

// containerHasTTY reports whether the container was created with a TTY.
func (h *Handler) containerHasTTY(r *http.Request, id string) bool {
	info, err := h.rt.InspectContainer(r.Context(), id)
	return err == nil && info != nil && info.Config != nil && info.Config.Tty
}

// bufFlushWriter flushes the buffered writer after every write so streamed
// output reaches the client immediately.
type bufFlushWriter struct{ bw *bufio.ReadWriter }

func (f bufFlushWriter) Write(p []byte) (int, error) {
	n, err := f.bw.Write(p)
	if err != nil {
		return n, err
	}
	return n, f.bw.Flush()
}

// attachWriters returns the stdout/stderr writers for a hijacked attach/exec
// stream. TTY streams are raw (stderr folded into stdout → nil); non-TTY streams
// use Docker's multiplexed-stream framing. Both flush per write.
func attachWriters(bw *bufio.ReadWriter, tty bool) (stdout, stderr io.Writer) {
	fw := bufFlushWriter{bw: bw}
	if tty {
		return fw, nil
	}
	return streamio.NewWriter(fw, streamio.Stdout), streamio.NewWriter(fw, streamio.Stderr)
}

func (h *Handler) WaitContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	condition := r.URL.Query().Get("condition")
	if condition == "" {
		condition = "not-running"
	}
	ch, err := h.rt.WaitContainer(r.Context(), id, condition)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	result := <-ch
	if result.Err != nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"StatusCode": -1,
			"Error":      map[string]string{"Message": result.Err.Error()},
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"StatusCode": result.ExitCode,
		"Error":      map[string]string{"Message": ""},
	})
}

func (h *Handler) RemoveContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	force := r.URL.Query().Get("force") == "1" || r.URL.Query().Get("force") == "true"
	removeVolumes := r.URL.Query().Get("v") == "1" || r.URL.Query().Get("v") == "true"
	if err := h.rt.RemoveContainer(r.Context(), id, force, removeVolumes); err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, err)
		} else {
			writeError(w, http.StatusInternalServerError, err)
		}
		return
	}
	h.bus.Publish(events.Event{Type: events.TypeContainer, Action: events.ActionDestroy, ID: id})
	writeNoContent(w)
}

func (h *Handler) GetContainerArchive(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	path := r.URL.Query().Get("path")
	rc, stat, err := h.rt.CopyFromContainer(r.Context(), id, path)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	defer rc.Close()

	statJSON, _ := json.Marshal(map[string]interface{}{
		"name":  stat.Name,
		"size":  stat.Size,
		"mode":  stat.Mode,
		"mtime": stat.Mtime.Format(time.RFC3339),
	})

	w.Header().Set("Content-Type", "application/x-tar")
	w.Header().Set("X-Docker-Container-Path-Stat", string(statJSON))
	w.WriteHeader(http.StatusOK)
	io.Copy(w, rc)
}

func (h *Handler) ExtractToContainer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	path := r.URL.Query().Get("path")
	noOverwriteDirNonDir := r.URL.Query().Get("noOverwriteDirNonDir") == "true"
	if err := h.rt.CopyToContainer(r.Context(), id, path, r.Body, !noOverwriteDirNonDir); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeNoContent(w)
}

func (h *Handler) HeadContainerArchive(w http.ResponseWriter, r *http.Request) {
	writeNoContent(w)
}

func (h *Handler) PruneContainers(w http.ResponseWriter, r *http.Request) {
	ctrs, _ := h.rt.ListContainers(r.Context(), true, nil)
	var deleted []string
	for _, c := range ctrs {
		if c.State != "running" {
			if err := h.rt.RemoveContainer(r.Context(), c.ID, false, false); err == nil {
				deleted = append(deleted, c.ID)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ContainersDeleted": deleted,
		"SpaceReclaimed":    0,
	})
}

func (h *Handler) CreateExec(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var body struct {
		AttachStdin  bool     `json:"AttachStdin"`
		AttachStdout bool     `json:"AttachStdout"`
		AttachStderr bool     `json:"AttachStderr"`
		Tty          bool     `json:"Tty"`
		Cmd          []string `json:"Cmd"`
		Env          []string `json:"Env"`
		WorkingDir   string   `json:"WorkingDir"`
		User         string   `json:"User"`
		Privileged   bool     `json:"Privileged"`
		Detach       bool     `json:"Detach"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	exec, err := h.rt.CreateExec(r.Context(), &runtime.ExecConfig{
		ContainerID:  id,
		Cmd:          body.Cmd,
		Env:          body.Env,
		WorkingDir:   body.WorkingDir,
		User:         body.User,
		AttachStdin:  body.AttachStdin,
		AttachStdout: body.AttachStdout,
		AttachStderr: body.AttachStderr,
		Tty:          body.Tty,
		Detach:       body.Detach,
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"Id": exec.ID})
}

func (h *Handler) StartExec(w http.ResponseWriter, r *http.Request) {
	execID := chi.URLParam(r, "id")
	var body struct {
		Detach bool `json:"Detach"`
		Tty    bool `json:"Tty"`
	}
	json.NewDecoder(r.Body).Decode(&body)

	conn, err := hijack.Hijack(w, r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer conn.Close()

	stdin := io.Reader(conn.Bufrw)
	stdout, stderr := attachWriters(conn.Bufrw, body.Tty)

	h.rt.StartExec(r.Context(), execID, stdin, stdout, stderr)
	conn.Bufrw.Flush()
}

func (h *Handler) ResizeExec(w http.ResponseWriter, r *http.Request) {
	execID := chi.URLParam(r, "id")
	h_val, _ := strconv.ParseUint(r.URL.Query().Get("h"), 10, 32)
	w_val, _ := strconv.ParseUint(r.URL.Query().Get("w"), 10, 32)
	if err := h.rt.ResizeExecTTY(r.Context(), execID, uint(h_val), uint(w_val)); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeNoContent(w)
}

func (h *Handler) InspectExec(w http.ResponseWriter, r *http.Request) {
	execID := chi.URLParam(r, "id")
	info, err := h.rt.InspectExec(r.Context(), execID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ID":          info.ID,
		"ContainerID": info.ContainerID,
		"Running":     info.Running,
		"ExitCode":    info.ExitCode,
		"Pid":         info.Pid,
		"ProcessConfig": map[string]interface{}{
			"tty":        false,
			"entrypoint": "",
			"arguments":  []string{},
			"privileged": false,
			"user":       "",
		},
	})
}

// ── Helpers ──────────────────────────────────────────────────────────────────

func containerSummary(c *runtime.ContainerInfo) map[string]interface{} {
	names := []string{c.Name}
	if !strings.HasPrefix(c.Name, "/") {
		names = []string{"/" + c.Name}
	}
	return map[string]interface{}{
		"Id":         c.ID,
		"Names":      names,
		"Image":      c.Image,
		"ImageID":    c.ImageID,
		"Command":    "",
		"Created":    c.CreatedAt.Unix(),
		"Status":     c.Status,
		"State":      string(c.State),
		"Ports":      []interface{}{},
		"Labels":     c.Labels,
		"SizeRw":     0,
		"SizeRootFs": 0,
		"HostConfig": map[string]string{"NetworkMode": "default"},
		"NetworkSettings": map[string]interface{}{
			"Networks": map[string]interface{}{},
		},
		"Mounts": []interface{}{},
	}
}

func containerDetail(c *runtime.ContainerInfo) map[string]interface{} {
	return map[string]interface{}{
		"Id":      c.ID,
		"Created": c.CreatedAt.Format(time.RFC3339Nano),
		"Path":    "",
		"Args":    []string{},
		"State": map[string]interface{}{
			"Status":     string(c.State),
			"Running":    c.State == "running",
			"Paused":     c.State == "paused",
			"Restarting": c.State == "restarting",
			"OOMKilled":  false,
			"Dead":       c.State == "dead",
			"Pid":        c.Pid,
			"ExitCode":   c.ExitCode,
			"Error":      "",
			"StartedAt":  c.StartedAt.Format(time.RFC3339Nano),
			"FinishedAt": c.FinishedAt.Format(time.RFC3339Nano),
		},
		"Image":           c.Image,
		"ResolvConfPath":  "",
		"HostnamePath":    "",
		"HostsPath":       "",
		"LogPath":         "",
		"Name":            c.Name,
		"RestartCount":    c.RestartCount,
		"Driver":          "overlay2",
		"Platform":        "linux",
		"MountLabel":      "",
		"ProcessLabel":    "",
		"AppArmorProfile": "",
		"ExecIDs":         nil,
		"HostConfig":      hostConfigJSON(c.Config),
		"GraphDriver":     map[string]interface{}{"Name": "overlay2"},
		"Mounts":          mountsJSON(c.Mounts),
		"Config": map[string]interface{}{
			"Hostname":     "",
			"Domainname":   "",
			"User":         "",
			"AttachStdin":  false,
			"AttachStdout": true,
			"AttachStderr": true,
			"ExposedPorts": map[string]interface{}{},
			"Tty":          false,
			"OpenStdin":    false,
			"StdinOnce":    false,
			"Env":          []string{},
			"Cmd":          []string{},
			"Image":        c.Image,
			"Volumes":      nil,
			"WorkingDir":   "",
			"Entrypoint":   []string{},
			"OnBuild":      nil,
			"Labels":       c.Labels,
		},
		"NetworkSettings": networkSettingsJSON(c.NetworkSettings),
	}
}

// hostConfigJSON renders the subset of HostConfig that comb applies today
// (NetworkMode + RestartPolicy), from the stored creation config.
func hostConfigJSON(cfg *runtime.ContainerConfig) map[string]interface{} {
	out := map[string]interface{}{
		"NetworkMode": "default",
		"RestartPolicy": map[string]interface{}{
			"Name":              "no",
			"MaximumRetryCount": 0,
		},
	}
	if cfg == nil {
		return out
	}
	if cfg.NetworkMode != "" {
		out["NetworkMode"] = cfg.NetworkMode
	}
	name := cfg.RestartPolicy.Name
	if name == "" {
		name = "no"
	}
	out["RestartPolicy"] = map[string]interface{}{
		"Name":              name,
		"MaximumRetryCount": cfg.RestartPolicy.MaximumRetryCount,
	}
	return out
}

// networkSettingsJSON renders runtime network settings into the Docker
// NetworkSettings shape, defaulting to empty values when networking is absent.
func networkSettingsJSON(ns *runtime.NetworkSettings) map[string]interface{} {
	out := map[string]interface{}{
		"Bridge":                 "",
		"SandboxID":              "",
		"HairpinMode":            false,
		"LinkLocalIPv6Address":   "",
		"LinkLocalIPv6PrefixLen": 0,
		"SandboxKey":             "",
		"SecondaryIPAddresses":   nil,
		"SecondaryIPv6Addresses": nil,
		"EndpointID":             "",
		"Gateway":                "",
		"GlobalIPv6Address":      "",
		"GlobalIPv6PrefixLen":    0,
		"IPAddress":              "",
		"IPPrefixLen":            0,
		"IPv6Gateway":            "",
		"MacAddress":             "",
		"Networks":               map[string]interface{}{},
		"Ports":                  map[string]interface{}{},
	}
	if ns == nil {
		return out
	}
	out["Gateway"] = ns.Gateway
	out["IPAddress"] = ns.IPAddress
	out["MacAddress"] = ns.MacAddress

	ports := map[string]interface{}{}
	for key, binds := range ns.Ports {
		arr := make([]map[string]interface{}, 0, len(binds))
		for _, b := range binds {
			arr = append(arr, map[string]interface{}{"HostIp": b.HostIP, "HostPort": b.HostPort})
		}
		ports[key] = arr
	}
	out["Ports"] = ports

	nets := map[string]interface{}{}
	for name, ep := range ns.Networks {
		nets[name] = map[string]interface{}{
			"NetworkID":   ep.NetworkID,
			"EndpointID":  ep.EndpointID,
			"Gateway":     ep.Gateway,
			"IPAddress":   ep.IPAddress,
			"MacAddress":  ep.MacAddress,
			"Aliases":     ep.Aliases,
			"IPPrefixLen": 16,
		}
	}
	out["Networks"] = nets
	return out
}

func mountsJSON(mounts []runtime.MountInfo) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(mounts))
	for _, m := range mounts {
		out = append(out, map[string]interface{}{
			"Type":        m.Type,
			"Name":        m.Name,
			"Source":      m.Source,
			"Destination": m.Destination,
			"Driver":      "local",
			"Mode":        m.Mode,
			"RW":          m.RW,
			"Propagation": "",
		})
	}
	return out
}

func statsToDocker(s *runtime.Stats) map[string]interface{} {
	return map[string]interface{}{
		"id":   s.ContainerID,
		"read": s.Read.Format(time.RFC3339Nano),
		"cpu_stats": map[string]interface{}{
			"cpu_usage": map[string]interface{}{
				"total_usage":         s.CPUStats.TotalUsage,
				"percpu_usage":        s.CPUStats.PerCPUUsage,
				"usage_in_kernelmode": uint64(0),
				"usage_in_usermode":   uint64(0),
			},
			"system_cpu_usage": s.CPUStats.SystemUsage,
			"online_cpus":      s.CPUStats.OnlineCPUs,
			"throttling_data": map[string]interface{}{
				"throttled_periods":       s.CPUStats.ThrottledPeriods,
				"throttled_time":          s.CPUStats.ThrottledTime,
				"throttled_periods_total": uint64(0),
			},
		},
		"memory_stats": map[string]interface{}{
			"usage":     s.MemoryStats.Usage,
			"max_usage": s.MemoryStats.MaxUsage,
			"limit":     s.MemoryStats.Limit,
			"stats":     s.MemoryStats.Stats,
		},
		"pids_stats": map[string]interface{}{
			"current": s.PidsStats.Current,
			"limit":   s.PidsStats.Limit,
		},
		"networks": s.Networks,
	}
}

func generateID() string {
	return fmt.Sprintf("%016x%016x", time.Now().UnixNano(), randUint64())
}

func generateName() string {
	adjectives := []string{"happy", "sad", "fast", "slow", "kind", "bold", "wise", "cool"}
	nouns := []string{"cat", "dog", "bird", "fish", "wolf", "bear", "deer", "fox"}
	a := adjectives[randUint64()%uint64(len(adjectives))]
	n := nouns[randUint64()%uint64(len(nouns))]
	return fmt.Sprintf("%s_%s", a, n)
}

func randUint64() uint64 {
	return uint64(time.Now().UnixNano()) ^ 0xdeadbeefcafe1234
}
