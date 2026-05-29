// Package network implements comb's local container networking: a Linux bridge
// with veth-pair attachments, simple IPAM, and port publishing via iptables.
//
// It is intentionally CNI-free (the host need not ship /opt/cni/bin plugins):
// the bridge and veths are managed directly with netlink, and published ports
// are wired with iptables DNAT rules.
package network

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"sync"

	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"
	"go.uber.org/zap"
)

const (
	// DefaultBridge is the name of the default bridge (Docker's is docker0).
	DefaultBridge = "comb0"
	// DefaultSubnet is the CIDR used for the default bridge.
	DefaultSubnet = "172.18.0.0/16"
	// DefaultGateway is the bridge address / container default gateway.
	DefaultGateway = "172.18.0.1"
)

// PortBinding describes a single published port (host side).
type PortBinding struct {
	HostIP   string
	HostPort string
}

// PortMap is a resolved host->container forward applied to iptables.
type PortMap struct {
	Proto         string // tcp/udp
	HostIP        string
	HostPort      int
	ContainerPort int
}

// Endpoint is a container's attachment to the bridge.
type Endpoint struct {
	ContainerID string
	IP          net.IP
	Gateway     net.IP
	MAC         string
	Mask        int
	HostVeth    string
	Ports       []PortMap
	proxies     []*tcpProxy
}

// Manager owns the default bridge, IPAM, and active endpoints.
type Manager struct {
	mu        sync.Mutex
	bridge    string
	ipnet     *net.IPNet
	gateway   net.IP
	ready     bool
	used      map[string]bool      // ip string -> allocated
	endpoints map[string]*Endpoint // containerID -> endpoint
	log       *zap.Logger
}

// NewManager builds a Manager for the default bridge. It does not touch the
// kernel until Ensure is called.
func NewManager(log *zap.Logger) (*Manager, error) {
	_, ipnet, err := net.ParseCIDR(DefaultSubnet)
	if err != nil {
		return nil, err
	}
	return &Manager{
		bridge:    DefaultBridge,
		ipnet:     ipnet,
		gateway:   net.ParseIP(DefaultGateway).To4(),
		used:      map[string]bool{},
		endpoints: map[string]*Endpoint{},
		log:       log,
	}, nil
}

// Ready reports whether the bridge has been successfully set up.
func (m *Manager) Ready() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ready
}

// Ensure creates and configures the default bridge if needed (idempotent):
// bridge link up, gateway address assigned, IP forwarding enabled, and a
// MASQUERADE rule for egress.
func (m *Manager) Ensure() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	link, err := netlink.LinkByName(m.bridge)
	if err != nil {
		br := &netlink.Bridge{LinkAttrs: netlink.LinkAttrs{Name: m.bridge}}
		if err := netlink.LinkAdd(br); err != nil {
			return fmt.Errorf("create bridge %s: %w", m.bridge, err)
		}
		link, err = netlink.LinkByName(m.bridge)
		if err != nil {
			return fmt.Errorf("lookup bridge %s: %w", m.bridge, err)
		}
	}
	if err := netlink.LinkSetUp(link); err != nil {
		return fmt.Errorf("bring bridge up: %w", err)
	}

	ones, _ := m.ipnet.Mask.Size()
	gwAddr := &netlink.Addr{IPNet: &net.IPNet{IP: m.gateway, Mask: net.CIDRMask(ones, 32)}}
	if err := netlink.AddrAdd(link, gwAddr); err != nil && !isExists(err) {
		return fmt.Errorf("assign gateway %s: %w", m.gateway, err)
	}

	if err := os.WriteFile("/proc/sys/net/ipv4/ip_forward", []byte("1\n"), 0644); err != nil {
		m.log.Warn("could not enable ip_forward", zap.Error(err))
	}
	// Allow DNAT of host loopback traffic (e.g. curl 127.0.0.1:<published>) to
	// reach the bridge subnet; without this the kernel drops it as a martian.
	rl := fmt.Sprintf("/proc/sys/net/ipv4/conf/%s/route_localnet", m.bridge)
	if err := os.WriteFile(rl, []byte("1\n"), 0644); err != nil {
		m.log.Warn("could not enable route_localnet", zap.Error(err))
	}

	// Egress NAT for the bridge subnet.
	if err := ensureRule("nat", "POSTROUTING",
		"-s", m.ipnet.String(), "!", "-o", m.bridge, "-j", "MASQUERADE"); err != nil {
		return fmt.Errorf("masquerade rule: %w", err)
	}
	// Allow forwarding to/from the bridge.
	_ = ensureRule("filter", "FORWARD", "-o", m.bridge, "-j", "ACCEPT")
	_ = ensureRule("filter", "FORWARD", "-i", m.bridge, "-j", "ACCEPT")

	m.ready = true
	m.reserve(m.gateway)
	return nil
}

// Attach allocates an IP, builds a veth pair, connects the host side to the
// bridge, and configures the peer inside the container's network namespace
// (identified by pid). requestedIP may be empty for dynamic allocation.
func (m *Manager) Attach(containerID string, pid int, requestedIP string) (*Endpoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		return nil, fmt.Errorf("network not initialized")
	}

	ip, err := m.allocate(requestedIP)
	if err != nil {
		return nil, err
	}
	ones, _ := m.ipnet.Mask.Size()

	br, err := netlink.LinkByName(m.bridge)
	if err != nil {
		m.release(ip)
		return nil, err
	}

	suffix := randHex(6)
	hostName := "veth" + suffix
	peerName := "vethp" + suffix
	veth := &netlink.Veth{
		LinkAttrs: netlink.LinkAttrs{Name: hostName},
		PeerName:  peerName,
	}
	if err := netlink.LinkAdd(veth); err != nil {
		m.release(ip)
		return nil, fmt.Errorf("create veth: %w", err)
	}

	cleanup := func() {
		if hl, e := netlink.LinkByName(hostName); e == nil {
			_ = netlink.LinkDel(hl)
		}
		m.release(ip)
	}

	hostLink, err := netlink.LinkByName(hostName)
	if err != nil {
		cleanup()
		return nil, err
	}
	if err := netlink.LinkSetMaster(hostLink, br); err != nil {
		cleanup()
		return nil, fmt.Errorf("attach veth to bridge: %w", err)
	}
	if err := netlink.LinkSetUp(hostLink); err != nil {
		cleanup()
		return nil, err
	}

	peerLink, err := netlink.LinkByName(peerName)
	if err != nil {
		cleanup()
		return nil, err
	}
	nsPath := fmt.Sprintf("/proc/%d/ns/net", pid)
	nsh, err := netns.GetFromPath(nsPath)
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("open netns %s: %w", nsPath, err)
	}
	defer nsh.Close()

	if err := netlink.LinkSetNsFd(peerLink, int(nsh)); err != nil {
		cleanup()
		return nil, fmt.Errorf("move veth into netns: %w", err)
	}

	mac, err := configureInNS(nsh, peerName, ip, ones, m.gateway)
	if err != nil {
		cleanup()
		return nil, err
	}

	ep := &Endpoint{
		ContainerID: containerID,
		IP:          ip,
		Gateway:     m.gateway,
		MAC:         mac,
		Mask:        ones,
		HostVeth:    hostName,
	}
	m.endpoints[containerID] = ep
	return ep, nil
}

// configureInNS renames the peer to eth0, assigns the IP, brings up lo+eth0 and
// installs the default route. Returns the peer MAC address.
func configureInNS(nsh netns.NsHandle, peerName string, ip net.IP, ones int, gw net.IP) (string, error) {
	h, err := netlink.NewHandleAt(nsh)
	if err != nil {
		return "", err
	}
	defer h.Close()

	peer, err := h.LinkByName(peerName)
	if err != nil {
		return "", err
	}
	if err := h.LinkSetName(peer, "eth0"); err != nil {
		return "", err
	}
	eth0, err := h.LinkByName("eth0")
	if err != nil {
		return "", err
	}
	addr := &netlink.Addr{IPNet: &net.IPNet{IP: ip, Mask: net.CIDRMask(ones, 32)}}
	if err := h.AddrAdd(eth0, addr); err != nil && !isExists(err) {
		return "", fmt.Errorf("assign container ip: %w", err)
	}
	if err := h.LinkSetUp(eth0); err != nil {
		return "", err
	}
	if lo, e := h.LinkByName("lo"); e == nil {
		_ = h.LinkSetUp(lo)
	}
	route := &netlink.Route{LinkIndex: eth0.Attrs().Index, Gw: gw}
	if err := h.RouteAdd(route); err != nil && !isExists(err) {
		return "", fmt.Errorf("add default route: %w", err)
	}
	return eth0.Attrs().HardwareAddr.String(), nil
}

// PublishPorts installs iptables DNAT rules mapping host ports to the
// container, recording them on the endpoint for later teardown.
func (m *Manager) PublishPorts(containerID string, bindings map[string][]PortBinding) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ep := m.endpoints[containerID]
	if ep == nil {
		return fmt.Errorf("no endpoint for %s", containerID)
	}
	for portProto, binds := range bindings {
		cport, proto := parsePortProto(portProto)
		if cport == 0 {
			continue
		}
		for _, b := range binds {
			if b.HostPort == "" {
				continue
			}
			hport := atoi(b.HostPort)
			if hport == 0 {
				continue
			}
			pm := PortMap{Proto: proto, HostIP: b.HostIP, HostPort: hport, ContainerPort: cport}
			if err := m.addPortRules(ep.IP, pm); err != nil {
				return err
			}
			ep.Ports = append(ep.Ports, pm)
			// Userland proxy guarantees host/loopback reachability (TCP only);
			// the iptables DNAT above is the fast path for external traffic.
			if proto == "tcp" {
				target := fmt.Sprintf("%s:%d", ep.IP.String(), cport)
				if px, perr := startTCPProxy(b.HostIP, hport, target); perr == nil {
					ep.proxies = append(ep.proxies, px)
				}
			}
		}
	}
	return nil
}

func (m *Manager) addPortRules(containerIP net.IP, pm PortMap) error {
	dest := fmt.Sprintf("%s:%d", containerIP.String(), pm.ContainerPort)
	hp := fmt.Sprintf("%d", pm.HostPort)
	cp := fmt.Sprintf("%d", pm.ContainerPort)

	// DNAT for traffic arriving from other interfaces (external/LAN). Locally
	// generated and loopback traffic is served by the userland proxy, so no
	// OUTPUT-chain rule is installed (which would otherwise hijack the packet
	// before it reaches the proxy socket).
	pre := []string{"-m", "addrtype", "--dst-type", "LOCAL",
		"-p", pm.Proto, "-m", pm.Proto, "--dport", hp, "-j", "DNAT", "--to-destination", dest}
	if pm.HostIP != "" && pm.HostIP != "0.0.0.0" {
		pre = append([]string{"-d", pm.HostIP}, pre...)
	}
	if err := ensureRule("nat", "PREROUTING", pre...); err != nil {
		return err
	}
	// Allow the forwarded traffic.
	fwd := []string{"-d", containerIP.String(), "-p", pm.Proto, "-m", pm.Proto, "--dport", cp, "-j", "ACCEPT"}
	return ensureRule("filter", "FORWARD", fwd...)
}

func (m *Manager) delPortRules(containerIP net.IP, pm PortMap) {
	dest := fmt.Sprintf("%s:%d", containerIP.String(), pm.ContainerPort)
	hp := fmt.Sprintf("%d", pm.HostPort)
	cp := fmt.Sprintf("%d", pm.ContainerPort)

	pre := []string{"-m", "addrtype", "--dst-type", "LOCAL",
		"-p", pm.Proto, "-m", pm.Proto, "--dport", hp, "-j", "DNAT", "--to-destination", dest}
	if pm.HostIP != "" && pm.HostIP != "0.0.0.0" {
		pre = append([]string{"-d", pm.HostIP}, pre...)
	}
	deleteRule("nat", "PREROUTING", pre...)
	deleteRule("filter", "FORWARD", "-d", containerIP.String(), "-p", pm.Proto, "-m", pm.Proto, "--dport", cp, "-j", "ACCEPT")
}

// Detach tears down a container's endpoint: removes port rules, deletes the
// host veth, and releases the IP. Safe to call for unknown containers.
func (m *Manager) Detach(containerID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ep := m.endpoints[containerID]
	if ep == nil {
		return
	}
	for _, px := range ep.proxies {
		px.Close()
	}
	for _, pm := range ep.Ports {
		m.delPortRules(ep.IP, pm)
	}
	if hl, err := netlink.LinkByName(ep.HostVeth); err == nil {
		_ = netlink.LinkDel(hl)
	}
	m.release(ep.IP)
	delete(m.endpoints, containerID)
}

// Endpoint returns the active endpoint for a container, if any.
func (m *Manager) Endpoint(containerID string) *Endpoint {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.endpoints[containerID]
}

// --- IPAM helpers (caller must hold m.mu) ---

func (m *Manager) allocate(requested string) (net.IP, error) {
	if requested != "" {
		ip := net.ParseIP(requested).To4()
		if ip == nil || !m.ipnet.Contains(ip) {
			return nil, fmt.Errorf("requested ip %q not in subnet", requested)
		}
		if m.used[ip.String()] {
			return nil, fmt.Errorf("ip %q already allocated", requested)
		}
		m.used[ip.String()] = true
		return ip, nil
	}
	base := binary.BigEndian.Uint32(m.ipnet.IP.To4())
	ones, bits := m.ipnet.Mask.Size()
	size := uint32(1) << uint(bits-ones)
	for off := uint32(2); off < size-1; off++ {
		cand := make(net.IP, 4)
		binary.BigEndian.PutUint32(cand, base+off)
		if !m.used[cand.String()] {
			m.used[cand.String()] = true
			return cand, nil
		}
	}
	return nil, fmt.Errorf("no free addresses in %s", m.ipnet)
}

func (m *Manager) reserve(ip net.IP) { m.used[ip.String()] = true }
func (m *Manager) release(ip net.IP) { delete(m.used, ip.String()) }

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}
