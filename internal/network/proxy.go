package network

import (
	"io"
	"net"
	"strconv"
	"time"
)

// tcpProxy is a minimal userland port forwarder (à la docker-proxy). It accepts
// connections on a host address and relays them to a container target. This
// guarantees host/loopback access to published ports regardless of kernel
// martian/route_localnet behavior; external traffic still takes the iptables
// DNAT fast path.
type tcpProxy struct {
	ln     net.Listener
	target string
}

func startTCPProxy(hostIP string, hostPort int, target string) (*tcpProxy, error) {
	if hostIP == "" {
		hostIP = "0.0.0.0"
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(hostIP, strconv.Itoa(hostPort)))
	if err != nil {
		return nil, err
	}
	p := &tcpProxy{ln: ln, target: target}
	go p.serve()
	return p, nil
}

func (p *tcpProxy) serve() {
	for {
		conn, err := p.ln.Accept()
		if err != nil {
			return // listener closed
		}
		go p.handle(conn)
	}
}

func (p *tcpProxy) handle(client net.Conn) {
	defer client.Close()
	upstream, err := net.DialTimeout("tcp", p.target, 5*time.Second)
	if err != nil {
		return
	}
	defer upstream.Close()
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		_, _ = io.Copy(dst, src)
		done <- struct{}{}
	}
	go cp(upstream, client)
	go cp(client, upstream)
	<-done
}

func (p *tcpProxy) Close() {
	if p.ln != nil {
		_ = p.ln.Close()
	}
}
