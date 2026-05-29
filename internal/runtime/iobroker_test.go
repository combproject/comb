package runtime

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// safeBuf is a goroutine-safe buffer for the async subscriber pump.
type safeBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *safeBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *safeBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func waitFor(t *testing.T, want string, get func() string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if get() == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %q, got %q", want, get())
}

func newTestBroker(t *testing.T) (*ioBroker, string) {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "output.log")
	lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		t.Fatal(err)
	}
	return &ioBroker{id: "c1", logPath: logPath, logFile: lf, subs: map[int]*ioSub{}}, logPath
}

func TestIOBrokerFanoutAndLog(t *testing.T) {
	b, logPath := newTestBroker(t)
	defer b.close()

	var out, errb safeBuf
	id := b.addSub(&out, &errb)

	b.broadcast([]byte("hello "), false)
	b.broadcast([]byte("world"), false)
	b.broadcast([]byte("oops"), true)

	waitFor(t, "hello world", out.String)
	waitFor(t, "oops", errb.String)

	b.removeSub(id)

	// The log file is the authoritative combined record.
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello worldoops" {
		t.Fatalf("log = %q, want %q", data, "hello worldoops")
	}

	// replayLog reproduces the captured bytes.
	var rep safeBuf
	b.replayLog(&rep)
	if rep.String() != "hello worldoops" {
		t.Fatalf("replay = %q", rep.String())
	}
}

// TestIOBrokerFoldsStderr verifies a nil stderr writer folds stderr into stdout
// (TTY / WebSocket raw streams).
func TestIOBrokerFoldsStderr(t *testing.T) {
	b, _ := newTestBroker(t)
	defer b.close()

	var out safeBuf
	b.addSub(&out, nil) // stderr nil → folded

	b.broadcast([]byte("a"), false)
	b.broadcast([]byte("b"), true)

	waitFor(t, "ab", out.String)
}

// TestIOBrokerDropsAfterRemove ensures a removed subscriber stops receiving.
func TestIOBrokerDropsAfterRemove(t *testing.T) {
	b, _ := newTestBroker(t)
	defer b.close()

	var out safeBuf
	id := b.addSub(&out, nil)
	b.broadcast([]byte("first"), false)
	waitFor(t, "first", out.String)

	b.removeSub(id)
	b.broadcast([]byte("second"), false)
	// Give any stray delivery a chance, then assert it did not arrive.
	time.Sleep(50 * time.Millisecond)
	if out.String() != "first" {
		t.Fatalf("got %q after remove, want %q", out.String(), "first")
	}
}
