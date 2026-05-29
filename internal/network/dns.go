package network

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// dnsServer is a tiny embedded resolver bound to a user-defined network's
// gateway. It answers A queries for sibling container names from the Manager's
// endpoint table and forwards everything else to the host's upstream resolvers.
type dnsServer struct {
	netID     string
	mgr       *Manager
	upstreams []string
	udp       *dns.Server
	tcp       *dns.Server
	client    *dns.Client
}

// startDNS binds udp+tcp listeners on nd.gateway:53 for embedded discovery.
func startDNS(m *Manager, nd *netDef) (*dnsServer, error) {
	addr := net.JoinHostPort(nd.gateway.String(), "53")
	s := &dnsServer{
		netID:     nd.id,
		mgr:       m,
		upstreams: upstreamServers(),
		client:    &dns.Client{Timeout: 4 * time.Second},
	}
	mux := dns.NewServeMux()
	mux.HandleFunc(".", s.handle)

	udpPC, err := net.ListenPacket("udp", addr)
	if err != nil {
		return nil, fmt.Errorf("dns udp listen %s: %w", addr, err)
	}
	tcpL, err := net.Listen("tcp", addr)
	if err != nil {
		udpPC.Close()
		return nil, fmt.Errorf("dns tcp listen %s: %w", addr, err)
	}
	s.udp = &dns.Server{PacketConn: udpPC, Handler: mux}
	s.tcp = &dns.Server{Listener: tcpL, Handler: mux}
	go s.udp.ActivateAndServe()
	go s.tcp.ActivateAndServe()
	return s, nil
}

// Close shuts the listeners down.
func (s *dnsServer) Close() {
	if s.udp != nil {
		_ = s.udp.Shutdown()
	}
	if s.tcp != nil {
		_ = s.tcp.Shutdown()
	}
}

func (s *dnsServer) handle(w dns.ResponseWriter, req *dns.Msg) {
	if len(req.Question) == 0 {
		dns.HandleFailed(w, req)
		return
	}
	q := req.Question[0]
	if q.Qtype == dns.TypeA {
		if ip, ok := s.mgr.lookup(s.netID, q.Name); ok {
			if v4 := ip.To4(); v4 != nil {
				resp := new(dns.Msg)
				resp.SetReply(req)
				resp.Authoritative = true
				resp.Answer = append(resp.Answer, &dns.A{
					Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 30},
					A:   v4,
				})
				_ = w.WriteMsg(resp)
				return
			}
		}
	}
	s.forward(w, req)
}

// forward proxies a query to the first responsive upstream resolver.
func (s *dnsServer) forward(w dns.ResponseWriter, req *dns.Msg) {
	for _, up := range s.upstreams {
		resp, _, err := s.client.Exchange(req, up)
		if err == nil && resp != nil {
			_ = w.WriteMsg(resp)
			return
		}
	}
	// No upstream answered: return an empty NXDOMAIN-ish reply rather than hang.
	resp := new(dns.Msg)
	resp.SetReply(req)
	resp.Rcode = dns.RcodeServerFailure
	_ = w.WriteMsg(resp)
}

var (
	upstreamOnce   sync.Once
	cachedUpstream []string
)

// upstreamServers parses the host /etc/resolv.conf for non-loopback nameservers,
// falling back to public resolvers. Loopback stub resolvers (systemd-resolved's
// 127.0.0.53) are unreachable from a container netns, so they are skipped.
func upstreamServers() []string {
	upstreamOnce.Do(func() {
		cachedUpstream = parseResolvConf("/etc/resolv.conf")
		if len(cachedUpstream) == 0 {
			cachedUpstream = []string{"8.8.8.8:53", "1.1.1.1:53"}
		}
	})
	return cachedUpstream
}

func parseResolvConf(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "nameserver") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		ip := net.ParseIP(fields[1])
		if ip == nil || ip.IsLoopback() {
			continue
		}
		out = append(out, net.JoinHostPort(fields[1], "53"))
	}
	return out
}
