package handlers

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	combruntime "github.com/combproject/comb/internal/runtime"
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
	var images []*combruntime.ImageInfo
	var containers []*combruntime.ContainerInfo
	if h.rt != nil {
		images, _ = h.rt.ListImages(r.Context(), nil)
		containers, _ = h.rt.ListContainers(r.Context(), true, nil)
	}

	vols := make([]*volumeEntry, 0, len(volumeStore))
	for _, v := range volumeStore {
		vols = append(vols, v)
	}

	writeJSON(w, http.StatusOK, computeSystemDF(images, containers, vols))
}

// computeSystemDF assembles the Docker `GET /system/df` response from runtime
// and volume data. Kept as a pure function so the aggregation is unit-testable
// without a live containerd backend.
func computeSystemDF(images []*combruntime.ImageInfo, containers []*combruntime.ContainerInfo, volumes []*volumeEntry) map[string]interface{} {
	imgList := make([]map[string]interface{}, 0, len(images))
	var layersSize int64
	for _, img := range images {
		layersSize += img.Size
		repoTags := img.RepoTags
		if repoTags == nil {
			repoTags = []string{"<none>:<none>"}
		}
		imgList = append(imgList, map[string]interface{}{
			"Id":          img.ID,
			"ParentId":    "",
			"RepoTags":    repoTags,
			"RepoDigests": img.RepoDigests,
			"Created":     img.Created.Unix(),
			"Size":        img.Size,
			"SharedSize":  int64(0),
			"VirtualSize": img.VirtualSize,
			"Labels":      img.Labels,
			"Containers":  int64(-1),
		})
	}

	ctrList := make([]map[string]interface{}, 0, len(containers))
	for _, c := range containers {
		ctrList = append(ctrList, map[string]interface{}{
			"Id":         c.ID,
			"Names":      []string{"/" + c.Name},
			"Image":      c.Image,
			"ImageID":    c.ImageID,
			"State":      string(c.State),
			"Status":     c.Status,
			"Created":    c.CreatedAt.Unix(),
			"SizeRw":     int64(0),
			"SizeRootFs": int64(0),
		})
	}

	volList := make([]map[string]interface{}, 0, len(volumes))
	for _, v := range volumes {
		volList = append(volList, map[string]interface{}{
			"Name":       v.Name,
			"Driver":     v.Driver,
			"Mountpoint": v.Mountpoint,
			"Scope":      "local",
			"UsageData": map[string]interface{}{
				"Size":     dirSize(v.Mountpoint),
				"RefCount": int64(-1),
			},
		})
	}

	return map[string]interface{}{
		"LayersSize": layersSize,
		"Images":     imgList,
		"Containers": ctrList,
		"Volumes":    volList,
		"BuildCache": []interface{}{},
	}
}

// dirSize returns the total size of files under path, or 0 if unavailable.
func dirSize(path string) int64 {
	if path == "" {
		return 0
	}
	var total int64
	_ = filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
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
