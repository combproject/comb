package handlers

import (
	"testing"
	"time"

	"go.uber.org/zap"
)

// TestVolumePersistRoundTrip verifies that the volume index survives a
// save/reload cycle (feature 010, FR-010-002).
func TestVolumePersistRoundTrip(t *testing.T) {
	dir := t.TempDir()

	// Isolate global state for this test.
	volumesMu.Lock()
	volumeStore = map[string]*volumeEntry{}
	volumesLoaded = false
	volumesMu.Unlock()

	volumeStore["myvol"] = &volumeEntry{
		Name:       "myvol",
		Driver:     "local",
		Mountpoint: dir + "/volumes/myvol/_data",
		Labels:     map[string]string{"app": "demo"},
		CreatedAt:  time.Now(),
	}
	persistVolumes(dir)

	// Simulate a restart: clear in-memory state and reload from disk.
	volumesMu.Lock()
	volumeStore = map[string]*volumeEntry{}
	volumesLoaded = false
	volumesMu.Unlock()

	restoreVolumes(dir, zap.NewNop())

	got, ok := volumeStore["myvol"]
	if !ok {
		t.Fatalf("volume not restored after reload")
	}
	if got.Driver != "local" || got.Labels["app"] != "demo" {
		t.Errorf("restored volume mismatch: %+v", got)
	}

	// Clean up global state so other tests start fresh.
	volumesMu.Lock()
	volumeStore = map[string]*volumeEntry{}
	volumesLoaded = false
	volumesMu.Unlock()
}
