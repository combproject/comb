package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/combproject/comb/internal/api"
	"github.com/combproject/comb/internal/config"
	"github.com/combproject/comb/internal/events"
	"github.com/combproject/comb/internal/runtime"
	"github.com/combproject/comb/pkg/version"
	"go.uber.org/zap"
)

// mockRuntime is a no-op runtime for unit testing the API layer. It embeds the
// Runtime interface (nil) so it satisfies the type; only the methods exercised
// by these tests are implemented.
type mockRuntime struct{ runtime.Runtime }

func (mockRuntime) ListNetworks(context.Context) ([]runtime.NetworkSummary, error) {
	return []runtime.NetworkSummary{
		{ID: "bridge", Name: "bridge", Driver: "bridge", Scope: "local"},
		{ID: "host", Name: "host", Driver: "host", Scope: "local"},
		{ID: "none", Name: "none", Driver: "null", Scope: "local"},
	}, nil
}

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	cfg := &config.Config{
		DataDir:    t.TempDir(),
		SocketPath: "/tmp/comb-test.sock",
	}
	log := zap.NewNop()
	bus := events.NewBus()
	srv := api.NewServer(cfg, mockRuntime{}, bus, log)
	return httptest.NewServer(srv.Handler())
}

func TestPing(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/_ping")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	if v := resp.Header.Get("Api-Version"); v != version.APIVersion {
		t.Errorf("expected Api-Version %s, got %s", version.APIVersion, v)
	}
}

func TestVersion(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/version")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var v map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	if v["Version"] != version.Version {
		t.Errorf("expected Version %s, got %v", version.Version, v["Version"])
	}
	if v["ApiVersion"] != version.APIVersion {
		t.Errorf("expected ApiVersion %s, got %v", version.APIVersion, v["ApiVersion"])
	}
}

func TestListNetworks(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/networks")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var nets []map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&nets); err != nil {
		t.Fatal(err)
	}
	// Default networks: bridge, host, none
	if len(nets) < 3 {
		t.Errorf("expected at least 3 default networks, got %d", len(nets))
	}
}
