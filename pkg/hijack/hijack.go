// Package hijack provides HTTP connection hijacking for Docker-compatible exec/attach.
package hijack

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
)

// Conn wraps a hijacked HTTP connection with its bufio.ReadWriter.
type Conn struct {
	net.Conn
	Bufrw *bufio.ReadWriter
}

// Hijack upgrades the HTTP connection to a raw TCP stream.
// It writes the 101 Switching Protocols response before returning.
func Hijack(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, fmt.Errorf("response writer does not support hijacking")
	}
	conn, bufrw, err := hj.Hijack()
	if err != nil {
		return nil, err
	}
	// Send the upgrade response
	resp := "HTTP/1.1 101 UPGRADED\r\n" +
		"Content-Type: application/vnd.docker.multiplexed-stream\r\n" +
		"Connection: Upgrade\r\n" +
		"Upgrade: tcp\r\n" +
		"\r\n"
	if _, err := bufrw.WriteString(resp); err != nil {
		conn.Close()
		return nil, err
	}
	if err := bufrw.Flush(); err != nil {
		conn.Close()
		return nil, err
	}
	return &Conn{Conn: conn, Bufrw: bufrw}, nil
}
