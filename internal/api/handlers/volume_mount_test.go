package handlers

import (
	"path/filepath"
	"testing"

	"github.com/combproject/comb/internal/config"
)

func TestResolveBinds(t *testing.T) {
	// Isolate the package-level volume store for this test.
	orig := volumeStore
	volumeStore = map[string]*volumeEntry{}
	defer func() { volumeStore = orig }()

	dataDir := t.TempDir()
	h := &Handler{cfg: &config.Config{DataDir: dataDir}}

	binds := []string{"/host/path:/abs", "myvol:/data"}
	mounts := []mountJSON{
		{Type: "volume", Source: "shared", Target: "/shared"},
		{Type: "bind", Source: "/etc/hosts", Target: "/etc/hosts", ReadOnly: true},
		{Type: "volume", Source: "ro-vol", Target: "/ro", ReadOnly: true},
	}

	got := h.resolveBinds(binds, mounts)

	wantVol := filepath.Join(dataDir, "volumes", "myvol", "_data")
	wantShared := filepath.Join(dataDir, "volumes", "shared", "_data")
	wantRO := filepath.Join(dataDir, "volumes", "ro-vol", "_data")
	want := []string{
		"/host/path:/abs",
		wantVol + ":/data",
		wantShared + ":/shared",
		"/etc/hosts:/etc/hosts:ro",
		wantRO + ":/ro:ro",
	}
	if len(got) != len(want) {
		t.Fatalf("resolveBinds returned %d entries, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d = %q, want %q", i, got[i], want[i])
		}
	}

	// Named volumes must be auto-created and registered in the store.
	for _, name := range []string{"myvol", "shared", "ro-vol"} {
		if _, ok := volumeStore[name]; !ok {
			t.Errorf("named volume %q was not auto-created", name)
		}
	}
	// A pre-existing absolute bind must not create a volume.
	if len(volumeStore) != 3 {
		t.Errorf("volumeStore has %d entries, want 3", len(volumeStore))
	}
}
