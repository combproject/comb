package wsutil

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"testing"
)

// TestAcceptKey uses the canonical example from RFC 6455 §1.3.
func TestAcceptKey(t *testing.T) {
	got := AcceptKey("dGhlIHNhbXBsZSBub25jZQ==")
	want := "s3pPLMBiTxaQ9kYGzzhZRbK+xOo="
	if got != want {
		t.Fatalf("AcceptKey = %q, want %q", got, want)
	}
}

func newPipeConn(t *testing.T) (*Conn, net.Conn) {
	t.Helper()
	srv, cli := net.Pipe()
	c := &Conn{conn: srv, rw: bufio.NewReadWriter(bufio.NewReader(srv), bufio.NewWriter(srv))}
	return c, cli
}

// maskedFrame builds a client→server data frame (FIN, binary, masked).
func maskedFrame(payload []byte) []byte {
	mask := [4]byte{0x12, 0x34, 0x56, 0x78}
	var f []byte
	f = append(f, 0x80|opBinary)
	n := len(payload)
	switch {
	case n < 126:
		f = append(f, 0x80|byte(n))
	case n < 1<<16:
		f = append(f, 0x80|126, byte(n>>8), byte(n))
	default:
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(n))
		f = append(f, 0x80|127)
		f = append(f, ext[:]...)
	}
	f = append(f, mask[:]...)
	for i, b := range payload {
		f = append(f, b^mask[i%4])
	}
	return f
}

func TestReadMaskedFrame(t *testing.T) {
	c, cli := newPipeConn(t)
	defer c.conn.Close()
	defer cli.Close()

	want := []byte("hello stdin")
	go func() { cli.Write(maskedFrame(want)) }()

	got := make([]byte, len(want))
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("read = %q, want %q", got, want)
	}
}

func TestWriteBinaryFrame(t *testing.T) {
	c, cli := newPipeConn(t)
	defer c.conn.Close()
	defer cli.Close()

	payload := []byte("container stdout")
	go func() { c.Write(payload) }()

	// Parse the server frame from the client side: unmasked binary FIN frame.
	r := bufio.NewReader(cli)
	h0, _ := r.ReadByte()
	h1, _ := r.ReadByte()
	if h0 != (0x80 | opBinary) {
		t.Fatalf("byte0 = %#x, want %#x", h0, 0x80|opBinary)
	}
	if h1&0x80 != 0 {
		t.Fatalf("server frame must not be masked")
	}
	n := int(h1 & 0x7f)
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		t.Fatalf("read payload: %v", err)
	}
	if string(buf) != string(payload) {
		t.Fatalf("payload = %q, want %q", buf, payload)
	}
}

// TestReadCloseFrame verifies a client close frame surfaces as io.EOF.
func TestReadCloseFrame(t *testing.T) {
	c, cli := newPipeConn(t)
	defer c.conn.Close()
	defer cli.Close()

	// Drain the server's echoed close frame (net.Pipe is synchronous; a real
	// socket would buffer it).
	go io.Copy(io.Discard, cli)

	// FIN + close, masked, zero-length payload.
	go func() { cli.Write([]byte{0x80 | opClose, 0x80, 0x00, 0x00, 0x00, 0x00}) }()

	buf := make([]byte, 4)
	if _, err := c.Read(buf); err != io.EOF {
		t.Fatalf("read after close = %v, want EOF", err)
	}
}
