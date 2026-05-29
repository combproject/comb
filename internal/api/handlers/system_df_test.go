package handlers

import (
	"testing"
	"time"

	combruntime "github.com/combproject/comb/internal/runtime"
)

// TestComputeSystemDF verifies the /system/df aggregation produces Docker-shaped
// data with correct totals from runtime + volume inputs.
func TestComputeSystemDF(t *testing.T) {
	images := []*combruntime.ImageInfo{
		{ID: "sha256:a", RepoTags: []string{"busybox:latest"}, Size: 100, VirtualSize: 100, Created: time.Unix(1, 0)},
		{ID: "sha256:b", RepoTags: []string{"nginx:1"}, Size: 250, VirtualSize: 250, Created: time.Unix(2, 0)},
	}
	containers := []*combruntime.ContainerInfo{
		{ID: "ctr1", Name: "web", Image: "nginx:1", State: combruntime.StateRunning, Status: "Up"},
	}
	vols := []*volumeEntry{
		{Name: "data", Driver: "local", Mountpoint: t.TempDir()},
	}

	df := computeSystemDF(images, containers, vols)

	if got := df["LayersSize"].(int64); got != 350 {
		t.Errorf("LayersSize = %d, want 350", got)
	}
	if imgs, ok := df["Images"].([]map[string]interface{}); !ok || len(imgs) != 2 {
		t.Errorf("Images = %v, want 2 entries", df["Images"])
	}
	if ctrs, ok := df["Containers"].([]map[string]interface{}); !ok || len(ctrs) != 1 {
		t.Errorf("Containers = %v, want 1 entry", df["Containers"])
	}
	if vlist, ok := df["Volumes"].([]map[string]interface{}); !ok || len(vlist) != 1 {
		t.Errorf("Volumes = %v, want 1 entry", df["Volumes"])
	} else {
		usage := vlist[0]["UsageData"].(map[string]interface{})
		if _, ok := usage["Size"].(int64); !ok {
			t.Errorf("Volume UsageData.Size missing or wrong type: %v", usage["Size"])
		}
	}
	if _, ok := df["BuildCache"]; !ok {
		t.Error("BuildCache key missing")
	}
}

// TestComputeSystemDFEmpty verifies empty inputs yield empty (non-nil) lists.
func TestComputeSystemDFEmpty(t *testing.T) {
	df := computeSystemDF(nil, nil, nil)
	if df["LayersSize"].(int64) != 0 {
		t.Errorf("LayersSize = %v, want 0", df["LayersSize"])
	}
	for _, k := range []string{"Images", "Containers", "Volumes"} {
		if df[k] == nil {
			t.Errorf("%s is nil, want empty slice", k)
		}
	}
}
