package handlers

import (
	"net/http"
	"os"
	"runtime"
	"time"

	"github.com/combproject/comb/pkg/version"
)

func (h *Handler) Ping(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func (h *Handler) Version(w http.ResponseWriter, r *http.Request) {
	hostname, _ := os.Hostname()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"Platform":      map[string]string{"Name": "comb"},
		"Version":       version.Version,
		"ApiVersion":    version.APIVersion,
		"MinAPIVersion": version.MinAPIVersion,
		"GitCommit":     "unknown",
		"GoVersion":     runtime.Version(),
		"Os":            runtime.GOOS,
		"Arch":          runtime.GOARCH,
		"KernelVersion": uname(),
		"BuildTime":     time.Now().Format(time.RFC3339),
		"Hostname":      hostname,
	})
}

func (h *Handler) Info(w http.ResponseWriter, r *http.Request) {
	hostname, _ := os.Hostname()
	running, paused, stopped, imgCount, ctrCount := 0, 0, 0, 0, 0
	if h.rt != nil {
		ctrs, _ := h.rt.ListContainers(r.Context(), true, nil)
		ctrCount = len(ctrs)
		for _, c := range ctrs {
			switch c.State {
			case "running":
				running++
			case "paused":
				paused++
			default:
				stopped++
			}
		}
		imgs, _ := h.rt.ListImages(r.Context(), nil)
		imgCount = len(imgs)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ID":                hostname,
		"Containers":        ctrCount,
		"ContainersRunning": running,
		"ContainersPaused":  paused,
		"ContainersStopped": stopped,
		"Images":            imgCount,
		"Driver":            "overlayfs",
		"MemoryLimit":       true,
		"SwapLimit":         true,
		"KernelMemory":      false,
		"CpuCfsPeriod":      true,
		"CpuCfsQuota":       true,
		"CPUShares":         true,
		"CPUSet":            true,
		"IPv4Forwarding":    true,
		"BridgeNfIptables":  true,
		"OomKillDisable":    false,
		"DockerRootDir":     h.cfg.DataDir,
		"HttpProxy":         "",
		"HttpsProxy":        "",
		"NoProxy":           "",
		"Name":              hostname,
		"ServerVersion":     version.Version,
		"OperatingSystem":   "Linux",
		"OSType":            "linux",
		"Architecture":      "x86_64",
		"NCPU":              runtime.NumCPU(),
		"MemTotal":          totalMemory(),
		"LoggingDriver":     "json-file",
		"CgroupDriver":      "cgroupfs",
		"CgroupVersion":     "2",
		"Swarm": map[string]interface{}{
			"LocalNodeState": "inactive",
		},
		"SecurityOptions": []string{},
		"Warnings":        []string{},
	})
}

func (h *Handler) SystemDF(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"LayersSize": 0,
		"Images":     []interface{}{},
		"Containers": []interface{}{},
		"Volumes":    []interface{}{},
		"BuildCache": []interface{}{},
	})
}

func uname() string {
	data, err := os.ReadFile("/proc/version")
	if err != nil {
		return "unknown"
	}
	s := string(data)
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

func totalMemory() int64 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	var total int64
	for _, line := range splitLines(string(data)) {
		var n int64
		if _, err := scanLine(line, "MemTotal:", &n); err == nil {
			return n * 1024
		}
	}
	return total
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i, c := range s {
		if c == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	return lines
}

func scanLine(line, prefix string, n *int64) (int, error) {
	if len(line) <= len(prefix) {
		return 0, errNoMatch
	}
	if line[:len(prefix)] != prefix {
		return 0, errNoMatch
	}
	rest := line[len(prefix):]
	var v int64
	cnt := 0
	inNum := false
	for _, c := range rest {
		if c >= '0' && c <= '9' {
			v = v*10 + int64(c-'0')
			inNum = true
			cnt++
		} else if inNum {
			break
		}
	}
	*n = v
	return cnt, nil
}

var errNoMatch = &noMatchErr{}

type noMatchErr struct{}

func (e *noMatchErr) Error() string { return "no match" }
