// Package wsutil implements the minimal slice of RFC 6455 (WebSocket) needed by
// comb's container attach endpoint: a server-side handshake plus a Conn that
// exposes the socket as an io.Reader/io.Writer of binary message payloads.
//
// It is intentionally dependency-free (no gorilla/coder websocket module),
// matching the project's hand-rolled-protocol approach. Only the data path used
// by attach is implemented: binary/text data frames in both directions, with
// client→server frames unmasked on read, server→client frames written unmasked,
// and ping/close control frames handled transparently.
package wsutil

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
)

// wsGUID is the RFC 6455 magic value appended to Sec-WebSocket-Key.
const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// Opcodes (RFC 6455 §5.2).
const (
	opContinuation = 0x0
	opText         = 0x1
	opBinary       = 0x2
	opClose        = 0x8
	opPing         = 0x9
	opPong         = 0xA
)

// AcceptKey computes the Sec-WebSocket-Accept value for a client key.
func AcceptKey(key string) string {
	h := sha1.New()
	io.WriteString(h, key+wsGUID)
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// IsWebSocketUpgrade reports whether r is a WebSocket upgrade request.
func IsWebSocketUpgrade(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket") &&
		strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade")
}

// Conn is an established WebSocket connection. Read returns the payload bytes of
// incoming data frames (stdin); Write emits each call as one binary data frame
// (stdout/stderr). Write is safe for concurrent use so stdout and stderr pumps
// can share a single Conn.
type Conn struct {
	conn net.Conn
	rw   *bufio.ReadWriter

	rmu  sync.Mutex
	rbuf []byte // undelivered payload from the current data frame

	wmu    sync.Mutex
	closed bool
}

// Upgrade performs the server handshake and hijacks the connection. It writes
// the 101 response before returning.
func Upgrade(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	if !IsWebSocketUpgrade(r) {
		return nil, fmt.Errorf("not a websocket upgrade request")
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		return nil, fmt.Errorf("missing Sec-WebSocket-Key")
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, fmt.Errorf("response writer does not support hijacking")
	}
	conn, bufrw, err := hj.Hijack()
	if err != nil {
		return nil, err
	}

	var b strings.Builder
	b.WriteString("HTTP/1.1 101 Switching Protocols\r\n")
	b.WriteString("Upgrade: websocket\r\n")
	b.WriteString("Connection: Upgrade\r\n")
	b.WriteString("Sec-WebSocket-Accept: " + AcceptKey(key) + "\r\n")
	// Echo a requested subprotocol if any (Docker uses none, but be permissive).
	if proto := r.Header.Get("Sec-WebSocket-Protocol"); proto != "" {
		first := strings.TrimSpace(strings.Split(proto, ",")[0])
		b.WriteString("Sec-WebSocket-Protocol: " + first + "\r\n")
	}
	b.WriteString("\r\n")

	if _, err := bufrw.WriteString(b.String()); err != nil {
		conn.Close()
		return nil, err
	}
	if err := bufrw.Flush(); err != nil {
		conn.Close()
		return nil, err
	}
	return &Conn{conn: conn, rw: bufrw}, nil
}

// Read returns bytes from incoming data frames, transparently answering pings
// and returning io.EOF on a close frame or peer disconnect.
func (c *Conn) Read(p []byte) (int, error) {
	c.rmu.Lock()
	defer c.rmu.Unlock()
	for len(c.rbuf) == 0 {
		payload, opcode, err := c.readFrame()
		if err != nil {
			return 0, err
		}
		switch opcode {
		case opText, opBinary, opContinuation:
			if len(payload) == 0 {
				continue
			}
			c.rbuf = payload
		case opPing:
			c.writeControl(opPong, payload)
		case opPong:
			// ignore
		case opClose:
			c.writeControl(opClose, nil)
			return 0, io.EOF
		}
	}
	n := copy(p, c.rbuf)
	c.rbuf = c.rbuf[n:]
	return n, nil
}

// Write sends p as a single binary data frame.
func (c *Conn) Write(p []byte) (int, error) {
	if err := c.writeFrame(opBinary, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Close sends a close frame (best-effort) and tears down the connection.
func (c *Conn) Close() error {
	c.wmu.Lock()
	if c.closed {
		c.wmu.Unlock()
		return nil
	}
	c.closed = true
	c.wmu.Unlock()
	c.writeControl(opClose, nil)
	return c.conn.Close()
}

// readFrame reads one frame, unmasking the payload if the client masked it.
func (c *Conn) readFrame() (payload []byte, opcode byte, err error) {
	var h [2]byte
	if _, err = io.ReadFull(c.rw, h[:]); err != nil {
		return nil, 0, err
	}
	opcode = h[0] & 0x0f
	masked := h[1]&0x80 != 0
	n := int(h[1] & 0x7f)
	switch n {
	case 126:
		var ext [2]byte
		if _, err = io.ReadFull(c.rw, ext[:]); err != nil {
			return nil, 0, err
		}
		n = int(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err = io.ReadFull(c.rw, ext[:]); err != nil {
			return nil, 0, err
		}
		n = int(binary.BigEndian.Uint64(ext[:]))
	}
	var mask [4]byte
	if masked {
		if _, err = io.ReadFull(c.rw, mask[:]); err != nil {
			return nil, 0, err
		}
	}
	payload = make([]byte, n)
	if _, err = io.ReadFull(c.rw, payload); err != nil {
		return nil, 0, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return payload, opcode, nil
}

// writeFrame writes a single unmasked FIN frame.
func (c *Conn) writeFrame(opcode byte, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.closed {
		return io.ErrClosedPipe
	}
	var hdr []byte
	hdr = append(hdr, 0x80|opcode) // FIN + opcode
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, byte(n))
	case n < 1<<16:
		hdr = append(hdr, 126, byte(n>>8), byte(n))
	default:
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(n))
		hdr = append(hdr, 127)
		hdr = append(hdr, ext[:]...)
	}
	if _, err := c.rw.Write(hdr); err != nil {
		return err
	}
	if len(payload) > 0 {
		if _, err := c.rw.Write(payload); err != nil {
			return err
		}
	}
	return c.rw.Flush()
}

// writeControl emits a control frame, ignoring errors (best-effort).
func (c *Conn) writeControl(opcode byte, payload []byte) {
	if len(payload) > 125 {
		payload = payload[:125]
	}
	_ = c.writeFrame(opcode, payload)
}
