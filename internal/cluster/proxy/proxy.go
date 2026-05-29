// Package proxy implements HTTP reverse-proxying of Docker API calls to the
// node that owns a given container, including hijacked connections for exec/attach.
package proxy

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

// Proxy forwards Docker API requests to a remote combd node.
type Proxy struct {
	client *http.Client
}

// New creates a Proxy that dials remote nodes over TCP.
func New() *Proxy {
	return &Proxy{
		client: &http.Client{
			Transport: &http.Transport{
				DialContext: (&net.Dialer{
					Timeout:   5 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				MaxIdleConns:          100,
				IdleConnTimeout:       90 * time.Second,
				TLSHandshakeTimeout:   5 * time.Second,
				ExpectContinueTimeout: 1 * time.Second,
			},
			Timeout: 0, // no timeout — streams can run indefinitely
		},
	}
}

// Forward proxies a standard HTTP request to the target address and writes
// the response back to w.  target is "http://host:port".
func (p *Proxy) Forward(w http.ResponseWriter, r *http.Request, target string) error {
	u, err := url.Parse(target)
	if err != nil {
		return fmt.Errorf("proxy target: %w", err)
	}

	rp := &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			req.URL.Scheme = u.Scheme
			req.URL.Host = u.Host
			req.Host = u.Host
			if r.Header.Get("X-Forwarded-For") == "" {
				req.Header.Set("X-Forwarded-For", r.RemoteAddr)
			}
		},
		Transport: p.client.Transport,
	}
	rp.ServeHTTP(w, r)
	return nil
}

// ForwardHijack proxies a request that expects an HTTP 101 upgrade (exec/attach).
// It performs a raw TCP dial, copies the request, then pipes both directions.
func (p *Proxy) ForwardHijack(ctx context.Context, w http.ResponseWriter, r *http.Request, targetAddr string) error {
	hj, ok := w.(http.Hijacker)
	if !ok {
		return fmt.Errorf("response writer does not support hijacking")
	}

	// Dial the remote node directly.
	remoteConn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", targetAddr)
	if err != nil {
		return fmt.Errorf("dial remote node %s: %w", targetAddr, err)
	}
	defer remoteConn.Close()

	// Forward the HTTP request to the remote node.
	if err := r.Write(remoteConn); err != nil {
		return fmt.Errorf("write request to remote: %w", err)
	}

	// Read the remote response (expect 101).
	remoteBuf := bufio.NewReader(remoteConn)
	resp, err := http.ReadResponse(remoteBuf, r)
	if err != nil {
		return fmt.Errorf("read remote response: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusSwitchingProtocols {
		// Not a hijack response — write it through normally.
		resp.Write(w) //nolint:errcheck
		return nil
	}

	// Hijack the local connection and pipe both sides.
	localConn, _, err := hj.Hijack()
	if err != nil {
		return fmt.Errorf("hijack local: %w", err)
	}
	defer localConn.Close()

	// Forward 101 response headers to the client.
	resp.Write(localConn) //nolint:errcheck

	done := make(chan struct{}, 2)
	go func() { copyConn(remoteConn, localConn); done <- struct{}{} }()
	go func() { copyConn(localConn, remoteConn); done <- struct{}{} }()

	select {
	case <-done:
	case <-ctx.Done():
	}
	return nil
}

func copyConn(dst, src net.Conn) {
	buf := make([]byte, 32*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			dst.Write(buf[:n]) //nolint:errcheck
		}
		if err != nil {
			break
		}
	}
}
