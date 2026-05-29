package harness

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/combproject/comb/internal/api"
	"github.com/combproject/comb/internal/config"
	"github.com/combproject/comb/internal/events"
	"go.uber.org/zap"
)

// Mode is the fixture mode for the daemon under test.
type Mode string

const (
	// ModeMock spins the real API server over httptest with a fake runtime.
	ModeMock Mode = "mock"
	// ModeLive dials a running combd via COMB_TEST_SOCKET / DOCKER_HOST.
	ModeLive Mode = "live"
)

// Daemon is a daemon-under-test fixture. In mock mode it owns an in-process
// httptest server; in live mode it dials an external combd unix socket.
type Daemon struct {
	Mode Mode
	URL  string
	HTTP *http.Client

	ts *httptest.Server
}

// liveSocket returns the configured live socket path, or "" if none.
func liveSocket() string {
	if s := os.Getenv("COMB_TEST_SOCKET"); s != "" {
		return s
	}
	if h := os.Getenv("DOCKER_HOST"); strings.HasPrefix(h, "unix://") {
		return strings.TrimPrefix(h, "unix://")
	}
	return ""
}

// LiveConfigured reports whether a live combd socket is configured via
// COMB_TEST_SOCKET or a unix:// DOCKER_HOST.
func LiveConfigured() bool { return liveSocket() != "" }

// New returns a Daemon fixture. If a live socket is configured it runs in live
// mode; otherwise it runs in mock mode with a fake runtime and isolated temp
// dir/socket (NFR-003). The server is torn down via t.Cleanup.
func New(t *testing.T) *Daemon {
	t.Helper()

	if sock := liveSocket(); sock != "" {
		return &Daemon{
			Mode: ModeLive,
			URL:  "http://localhost",
			HTTP: &http.Client{
				Timeout: 30 * time.Second,
				Transport: &http.Transport{
					DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
						return (&net.Dialer{}).DialContext(ctx, "unix", sock)
					},
				},
			},
		}
	}

	cfg := &config.Config{
		DataDir:    t.TempDir(),
		SocketPath: t.TempDir() + "/combd.sock",
	}
	srv := api.NewServer(cfg, fakeRuntime{}, events.NewBus(), zap.NewNop())
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	return &Daemon{
		Mode: ModeMock,
		URL:  ts.URL,
		HTTP: ts.Client(),
		ts:   ts,
	}
}

// IsLive reports whether the fixture targets a real daemon.
func (d *Daemon) IsLive() bool { return d.Mode == ModeLive }

// RawConn opens a raw connection to the daemon for protocol upgrades
// (hijacked attach, WebSocket). The caller writes the HTTP request line/headers
// and reads the upgrade response directly.
func (d *Daemon) RawConn(t *testing.T) net.Conn {
	t.Helper()
	if d.Mode == ModeLive {
		c, err := net.Dial("unix", liveSocket())
		if err != nil {
			t.Fatalf("dial live socket: %v", err)
		}
		return c
	}
	host := strings.TrimPrefix(d.URL, "http://")
	c, err := net.Dial("tcp", host)
	if err != nil {
		t.Fatalf("dial mock server: %v", err)
	}
	return c
}

// Do performs an HTTP request against the daemon. The path must start with "/".
func (d *Daemon) Do(t *testing.T, method, path string, body any) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, d.URL+path, encodeBody(body))
	if err != nil {
		t.Fatalf("build request %s %s: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := d.HTTP.Do(req)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, path, err)
	}
	return resp
}
