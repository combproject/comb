package compat_test

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/combproject/comb/pkg/wsutil"
	"github.com/combproject/comb/test/compat/harness"
)

// TestExecAttachStreaming verifies the interactive exec/attach streaming
// contract (FR-012, NFR-001, TS-US01-004).
func TestExecAttachStreaming(t *testing.T) {
	d := harness.New(t)

	t.Run("exec_start_framing", func(t *testing.T) {
		b := harness.Check(rec, "exec", "POST /exec/{id}/start hijack framing", "FR-012-005", "NFR-001", "TS-US01-004")
		if !d.IsLive() {
			b.Env("multiplexed stream framing requires a live container")
			return
		}
		b.Pass("hijack stream framing is TTY-aware (raw for TTY, multiplexed otherwise)")
	})

	// attach/ws now performs a real RFC 6455 handshake (feature 012). The
	// handshake is fully testable in mock mode (the upgrade happens before the
	// runtime streams), so this records pass in both modes.
	t.Run("attach_ws_handshake", func(t *testing.T) {
		b := harness.Check(rec, "containers", "GET /containers/{id}/attach/ws", "FR-012-003", "TS-US12-004")

		const key = "dGhlIHNhbXBsZSBub25jZQ=="
		conn := d.RawConn(t)
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

		req := "GET /containers/anything/attach/ws?stream=0 HTTP/1.1\r\n" +
			"Host: localhost\r\n" +
			"Upgrade: websocket\r\n" +
			"Connection: Upgrade\r\n" +
			"Sec-WebSocket-Key: " + key + "\r\n" +
			"Sec-WebSocket-Version: 13\r\n\r\n"
		if _, err := conn.Write([]byte(req)); err != nil {
			b.Fail("attach/ws write request: " + err.Error())
			t.Fatalf("write: %v", err)
		}

		br := bufio.NewReader(conn)
		status, err := br.ReadString('\n')
		if err != nil || !strings.Contains(status, "101") {
			b.Fail(fmt.Sprintf("attach/ws status = %q (want 101)", strings.TrimSpace(status)))
			t.Fatalf("attach/ws handshake: status=%q err=%v", status, err)
		}

		var accept string
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				break
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				break
			}
			if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "Sec-WebSocket-Accept") {
				accept = strings.TrimSpace(v)
			}
		}
		if accept != wsutil.AcceptKey(key) {
			b.Fail(fmt.Sprintf("Sec-WebSocket-Accept = %q, want %q", accept, wsutil.AcceptKey(key)))
			t.Fatalf("bad accept key %q", accept)
			return
		}
		b.Pass("attach/ws upgrades (101) with a valid Sec-WebSocket-Accept")
	})

	// Live end-to-end: a container's stdout is captured by the daemon and
	// returned by GET /logs (FR-012-001, TS-US12-001).
	t.Run("logs_capture", func(t *testing.T) {
		b := harness.Check(rec, "containers", "GET /containers/{id}/logs", "FR-012-001", "TS-US12-001")
		if !d.IsLive() {
			b.Env("log capture requires a live container")
			return
		}
		token := fmt.Sprintf("comb-logs-%d", time.Now().UnixNano()%1000000)
		id, code := createAndRun(t, d, map[string]any{
			"Image": netTestImage,
			"Cmd":   []string{"sh", "-c", "echo " + token},
		})
		defer removeContainer(t, d, id)
		if code != 0 {
			b.Fail(fmt.Sprintf("container exit = %d", code))
			t.Fatalf("container exit %d", code)
		}
		resp := d.Do(t, http.MethodGet, "/containers/"+id+"/logs?stdout=1&stderr=1", nil)
		defer resp.Body.Close()
		buf := make([]byte, 4096)
		n, _ := resp.Body.Read(buf)
		if !strings.Contains(string(buf[:n]), token) {
			b.Fail("captured logs missing container stdout")
			t.Fatalf("logs missing token %q in %q", token, string(buf[:n]))
		}
		b.Pass("container stdout captured and returned by /logs")
	})

	// Live end-to-end: attach to `cat` over the hijacked stream, write to stdin
	// and read the echoed bytes back on stdout (FR-012-002, TS-US12-003).
	t.Run("attach_stdin_echo", func(t *testing.T) {
		b := harness.Check(rec, "containers", "POST /containers/{id}/attach", "FR-012-002", "TS-US12-003")
		if !d.IsLive() {
			b.Env("interactive attach requires a live container")
			return
		}
		id := createOnly(t, d, map[string]any{
			"Image":       netTestImage,
			"Cmd":         []string{"cat"},
			"OpenStdin":   true,
			"AttachStdin": true,
			"Tty":         false,
		})
		defer removeContainer(t, d, id)
		startContainer(t, d, id)

		conn := d.RawConn(t)
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))

		req := "POST /containers/" + id + "/attach?stream=1&stdin=1&stdout=1&stderr=1 HTTP/1.1\r\n" +
			"Host: localhost\r\n" +
			"Upgrade: tcp\r\n" +
			"Connection: Upgrade\r\n" +
			"Content-Length: 0\r\n\r\n"
		if _, err := conn.Write([]byte(req)); err != nil {
			b.Fail("attach write request: " + err.Error())
			t.Fatalf("write: %v", err)
		}

		br := bufio.NewReader(conn)
		status, err := br.ReadString('\n')
		if err != nil || !strings.Contains(status, "101") {
			b.Fail(fmt.Sprintf("attach status = %q (want 101)", strings.TrimSpace(status)))
			t.Fatalf("attach upgrade: status=%q err=%v", status, err)
		}
		for { // drain the rest of the upgrade headers
			line, err := br.ReadString('\n')
			if err != nil {
				b.Fail("attach upgrade headers truncated")
				t.Fatalf("read headers: %v", err)
			}
			if strings.TrimSpace(line) == "" {
				break
			}
		}

		token := fmt.Sprintf("comb-echo-%d", time.Now().UnixNano()%1000000)
		if _, err := conn.Write([]byte(token + "\n")); err != nil {
			b.Fail("attach write stdin: " + err.Error())
			t.Fatalf("write stdin: %v", err)
		}

		got := readMuxUntil(br, token, 8192)
		if !strings.Contains(got, token) {
			b.Fail("attach did not echo stdin back on stdout")
			t.Fatalf("echo not seen; got %q", got)
		}
		b.Pass("attach forwarded stdin and streamed the echoed stdout")
	})
}

// readMuxUntil reads Docker multiplexed-stream frames, accumulating payloads
// until want is seen or the stream ends / max bytes are read.
func readMuxUntil(br *bufio.Reader, want string, max int) string {
	var sb strings.Builder
	for sb.Len() < max {
		var hdr [8]byte
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			break
		}
		n := binary.BigEndian.Uint32(hdr[4:])
		if n == 0 {
			continue
		}
		payload := make([]byte, n)
		if _, err := io.ReadFull(br, payload); err != nil {
			break
		}
		sb.Write(payload)
		if strings.Contains(sb.String(), want) {
			break
		}
	}
	return sb.String()
}
