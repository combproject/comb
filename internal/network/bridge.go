// Package network implements comb's local container networking: Linux bridges
// with veth-pair attachments, simple IPAM, and port publishing via iptables.
//
// It is intentionally CNI-free (the host need not ship /opt/cni/bin plugins):
// bridges and veths are managed directly with netlink, and published ports are
// wired with iptables DNAT rules plus a userland proxy for loopback access.
//
// A single default bridge ("bridge" → comb0) is created at Ensure; additional
// user-defined bridge networks (feature 008) are created on demand and get
// their own /24 subnet and br-<id> bridge.
package network

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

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
	// defaultNetworkID is the stable id/name of the default bridge network.
	defaultNetworkID = "bridge"
	// userSubnetBase is the /16 from which user-defined /24 networks are carved.
	userSubnetBase = "172.19.0.0/16"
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

// Endpoint is a container's attachment to one network.
type Endpoint struct {
	ContainerID string
	NetworkID   string
	NetworkName string
	IfName      string // eth0, eth1, ...
	IP          net.IP
	Gateway     net.IP
	MAC         string
	Mask        int
	HostVeth    string
	Names       []string // canonical name + short id (for embedded DNS)
	Ports       []PortMap
	proxies     []*tcpProxy
}

// netDef is an internal definition of a managed network.
type netDef struct {
	id       string
	name     string
	driver   string // bridge | host | null
	bridge   string // ifname (empty for host/none)
	ipnet    *net.IPNet
	gateway  net.IP
	internal bool
	options  map[string]string
	labels   map[string]string
	created  time.Time
	used     map[string]bool // allocated IPs in this network
	dns      *dnsServer      // embedded resolver (user-defined networks only)
}

// NetworkContainer summarizes a container attached to a network.
type NetworkContainer struct {
	Name        string
	EndpointID  string
	IPv4Address string
	MacAddress  string
}

// NetworkInfo is the read model returned to the API layer.
type NetworkInfo struct {
	ID         string
	Name       string
	Driver     string
	Scope      string
	Subnet     string
	Gateway    string
	Internal   bool
	Attachable bool
	Options    map[string]string
	Labels     map[string]string
	Created    time.Time
	Containers map[string]NetworkContainer
}

// Manager owns the managed networks, IPAM, and active endpoints.
type Manager struct {
	mu        sync.Mutex
	ready     bool
	nets      map[string]*netDef     // by id
	byName    map[string]string      // name -> id
	endpoints map[string][]*Endpoint // containerID -> endpoints (one per network)
	subnetIdx int                    // next user /24 offset
	stateDir  string                 // persistence dir ("" disables, feature 010)
	log       *zap.Logger
}

// NewManager builds a Manager. stateDir is where user-defined networks are
// persisted (empty disables persistence). It does not touch the kernel until
// Ensure.
func NewManager(log *zap.Logger, stateDir string) (*Manager, error) {
	return &Manager{
		nets:      map[string]*netDef{},
		byName:    map[string]string{},
		endpoints: map[string][]*Endpoint{},
		stateDir:  stateDir,
		log:       log,
	}, nil
}

// Ready reports whether the default bridge has been successfully set up.
func (m *Manager) Ready() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ready
}

// Ensure creates and configures the default bridge if needed (idempotent) and
// registers the host/none pseudo-networks.
func (m *Manager) Ensure() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	_, ipnet, err := net.ParseCIDR(DefaultSubnet)
	if err != nil {
		return err
	}
	def := &netDef{
		id:      defaultNetworkID,
		name:    defaultNetworkID,
		driver:  "bridge",
		bridge:  DefaultBridge,
		ipnet:   ipnet,
		gateway: net.ParseIP(DefaultGateway).To4(),
		created: time.Now(),
		used:    map[string]bool{},
	}
	if err := m.setupBridge(def); err != nil {
		return err
	}
	m.nets[def.id] = def
	m.byName[def.name] = def.id

	// host / none pseudo-networks (listed but have no bridge).
	m.nets["host"] = &netDef{id: "host", name: "host", driver: "host", created: time.Now()}
	m.byName["host"] = "host"
	m.nets["none"] = &netDef{id: "none", name: "none", driver: "null", created: time.Now()}
	m.byName["none"] = "none"

	if err := os.WriteFile("/proc/sys/net/ipv4/ip_forward", []byte("1\n"), 0644); err != nil {
		m.log.Warn("could not enable ip_forward", zap.Error(err))
	}

	m.ready = true

	// Restore user-defined networks persisted before a restart (feature 010).
	m.loadPersistedLocked()
	return nil
}

// setupBridge creates/configures a bridge for nd (caller holds m.mu).
func (m *Manager) setupBridge(nd *netDef) error {
	link, err := netlink.LinkByName(nd.bridge)
	if err != nil {
		br := &netlink.Bridge{LinkAttrs: netlink.LinkAttrs{Name: nd.bridge}}
		if err := netlink.LinkAdd(br); err != nil {
			return fmt.Errorf("create bridge %s: %w", nd.bridge, err)
		}
		link, err = netlink.LinkByName(nd.bridge)
		if err != nil {
			return fmt.Errorf("lookup bridge %s: %w", nd.bridge, err)
		}
	}
	if err := netlink.LinkSetUp(link); err != nil {
		return fmt.Errorf("bring bridge up: %w", err)
	}

	ones, _ := nd.ipnet.Mask.Size()
	gwAddr := &netlink.Addr{IPNet: &net.IPNet{IP: nd.gateway, Mask: net.CIDRMask(ones, 32)}}
	if err := netlink.AddrAdd(link, gwAddr); err != nil && !isExists(err) {
		return fmt.Errorf("assign gateway %s: %w", nd.gateway, err)
	}

	// Allow DNAT of host loopback traffic to reach the bridge subnet.
	rl := fmt.Sprintf("/proc/sys/net/ipv4/conf/%s/route_localnet", nd.bridge)
	_ = os.WriteFile(rl, []byte("1\n"), 0644)

	if !nd.internal {
		if err := ensureRule("nat", "POSTROUTING",
			"-s", nd.ipnet.String(), "!", "-o", nd.bridge, "-j", "MASQUERADE"); err != nil {
			return fmt.Errorf("masquerade rule: %w", err)
		}
	}
	_ = ensureRule("filter", "FORWARD", "-o", nd.bridge, "-j", "ACCEPT")
	_ = ensureRule("filter", "FORWARD", "-i", nd.bridge, "-j", "ACCEPT")

	nd.used[nd.gateway.String()] = true
	return nil
}

// CreateNetworkOptions describes a user-defined network to create.
type CreateNetworkOptions struct {
	Name       string
	Driver     string
	Subnet     string
	Gateway    string
	Internal   bool
	Attachable bool
	Options    map[string]string
	Labels     map[string]string
}

// CreateNetwork provisions a user-defined bridge network and returns its id.
func (m *Manager) CreateNetwork(opts CreateNetworkOptions) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		return "", fmt.Errorf("network not initialized")
	}
	if opts.Name == "" {
		return "", fmt.Errorf("network name is required")
	}
	if _, ok := m.byName[opts.Name]; ok {
		return "", fmt.Errorf("network with name %s already exists", opts.Name)
	}
	driver := opts.Driver
	if driver == "" {
		driver = "bridge"
	}
	if driver != "bridge" {
		return "", fmt.Errorf("unsupported network driver %q (only bridge)", driver)
	}

	ipnet, gw, err := m.allocSubnet(opts.Subnet, opts.Gateway)
	if err != nil {
		return "", err
	}

	id := randHex(12)
	nd := &netDef{
		id:       id,
		name:     opts.Name,
		driver:   driver,
		bridge:   "br-" + id,
		ipnet:    ipnet,
		gateway:  gw,
		internal: opts.Internal,
		options:  opts.Options,
		labels:   opts.Labels,
		created:  time.Now(),
		used:     map[string]bool{},
	}
	if err := m.setupBridge(nd); err != nil {
		return "", err
	}
	m.nets[id] = nd
	m.byName[opts.Name] = id

	// Embedded DNS for service discovery on this network (best-effort).
	if srv, derr := startDNS(m, nd); derr != nil {
		m.log.Warn("embedded DNS unavailable", zap.String("network", nd.name), zap.Error(derr))
	} else {
		nd.dns = srv
	}
	m.persistLocked()
	return id, nil
}

// allocSubnet returns an explicit subnet/gateway or carves the next free /24
// out of userSubnetBase (caller holds m.mu).
func (m *Manager) allocSubnet(subnet, gateway string) (*net.IPNet, net.IP, error) {
	if subnet != "" {
		_, ipnet, err := net.ParseCIDR(subnet)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid subnet %q: %w", subnet, err)
		}
		gw := net.ParseIP(gateway).To4()
		if gw == nil {
			gw = nextIP(ipnet.IP.To4(), 1)
		}
		return ipnet, gw, nil
	}
	_, base, _ := net.ParseCIDR(userSubnetBase)
	baseN := binary.BigEndian.Uint32(base.IP.To4())
	for ; m.subnetIdx < 256; m.subnetIdx++ {
		candidate := make(net.IP, 4)
		binary.BigEndian.PutUint32(candidate, baseN+uint32(m.subnetIdx)<<8)
		ipnet := &net.IPNet{IP: candidate, Mask: net.CIDRMask(24, 32)}
		if !m.subnetTaken(ipnet) {
			m.subnetIdx++
			return ipnet, nextIP(candidate, 1), nil
		}
	}
	return nil, nil, fmt.Errorf("no free subnet available")
}

func (m *Manager) subnetTaken(ipnet *net.IPNet) bool {
	for _, nd := range m.nets {
		if nd.ipnet != nil && nd.ipnet.IP.Equal(ipnet.IP) {
			return true
		}
	}
	return false
}

// RemoveNetwork deletes a user-defined network (and its bridge) by id or name.
func (m *Manager) RemoveNetwork(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	nd := m.resolve(key)
	if nd == nil {
		return fmt.Errorf("network %s not found", key)
	}
	if nd.id == defaultNetworkID || nd.driver == "host" || nd.driver == "null" {
		return fmt.Errorf("%s is a predefined network and cannot be removed", nd.name)
	}
	for _, eps := range m.endpoints {
		for _, ep := range eps {
			if ep.NetworkID == nd.id {
				return fmt.Errorf("network %s has active endpoints", nd.name)
			}
		}
	}
	if nd.dns != nil {
		nd.dns.Close()
	}
	if nd.bridge != "" {
		if link, err := netlink.LinkByName(nd.bridge); err == nil {
			_ = netlink.LinkDel(link)
		}
		if !nd.internal {
			deleteRule("nat", "POSTROUTING", "-s", nd.ipnet.String(), "!", "-o", nd.bridge, "-j", "MASQUERADE")
		}
		deleteRule("filter", "FORWARD", "-o", nd.bridge, "-j", "ACCEPT")
		deleteRule("filter", "FORWARD", "-i", nd.bridge, "-j", "ACCEPT")
	}
	delete(m.nets, nd.id)
	delete(m.byName, nd.name)
	m.persistLocked()
	return nil
}

// resolve finds a network by id (full or prefix) or name (caller holds m.mu).
func (m *Manager) resolve(key string) *netDef {
	if key == "" {
		return nil
	}
	if id, ok := m.byName[key]; ok {
		return m.nets[id]
	}
	if nd, ok := m.nets[key]; ok {
		return nd
	}
	for id, nd := range m.nets {
		if len(key) >= 6 && len(id) >= len(key) && id[:len(key)] == key {
			return nd
		}
	}
	return nil
}

// ListNetworks returns all managed networks.
func (m *Manager) ListNetworks() []NetworkInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]NetworkInfo, 0, len(m.nets))
	for _, nd := range m.nets {
		out = append(out, m.infoLocked(nd))
	}
	return out
}

// InspectNetwork returns one network by id or name.
func (m *Manager) InspectNetwork(key string) (*NetworkInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	nd := m.resolve(key)
	if nd == nil {
		return nil, fmt.Errorf("network %s not found", key)
	}
	info := m.infoLocked(nd)
	return &info, nil
}

func (m *Manager) infoLocked(nd *netDef) NetworkInfo {
	info := NetworkInfo{
		ID:         nd.id,
		Name:       nd.name,
		Driver:     nd.driver,
		Scope:      "local",
		Internal:   nd.internal,
		Options:    nd.options,
		Labels:     nd.labels,
		Created:    nd.created,
		Containers: map[string]NetworkContainer{},
	}
	if nd.ipnet != nil {
		info.Subnet = nd.ipnet.String()
		info.Gateway = nd.gateway.String()
	}
	for cid, eps := range m.endpoints {
		for _, ep := range eps {
			if ep.NetworkID == nd.id {
				ones := ep.Mask
				info.Containers[cid] = NetworkContainer{
					EndpointID:  ep.HostVeth,
					IPv4Address: fmt.Sprintf("%s/%d", ep.IP.String(), ones),
					MacAddress:  ep.MAC,
				}
			}
		}
	}
	return info
}

// Gateway returns the gateway IP of a network (by id or name), or "" if the
// network is unknown or has no bridge.
func (m *Manager) Gateway(netKey string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if netKey == "" || netKey == "default" {
		netKey = defaultNetworkID
	}
	nd := m.resolve(netKey)
	if nd == nil || nd.gateway == nil {
		return "", false
	}
	return nd.gateway.String(), true
}

// IsUserDefined reports whether netKey names a user-created bridge network
// (i.e. not the default bridge, host, or none).
func (m *Manager) IsUserDefined(netKey string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	nd := m.resolve(netKey)
	return nd != nil && nd.bridge != "" && nd.id != defaultNetworkID
}

// lookup resolves a name to an IP among the endpoints attached to netID.
func (m *Manager) lookup(netID, name string) (net.IP, bool) {
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, eps := range m.endpoints {
		for _, ep := range eps {
			if ep.NetworkID != netID {
				continue
			}
			for _, n := range ep.Names {
				if n == name {
					return ep.IP, true
				}
			}
		}
	}
	return nil, false
}

// Attach connects a container to the named network (or the default bridge when
// netKey is empty/"default"/"bridge"), allocating an interface name based on the
// number of existing attachments.
func (m *Manager) Attach(containerID, netKey string, pid int, requestedIP string, names []string) (*Endpoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		return nil, fmt.Errorf("network not initialized")
	}
	if netKey == "" || netKey == "default" {
		netKey = defaultNetworkID
	}
	nd := m.resolve(netKey)
	if nd == nil {
		return nil, fmt.Errorf("network %s not found", netKey)
	}
	if nd.bridge == "" {
		return nil, fmt.Errorf("network %s (%s) has no bridge", nd.name, nd.driver)
	}

	ifName := fmt.Sprintf("eth%d", len(m.endpoints[containerID]))
	ep, err := m.attachLocked(nd, containerID, ifName, pid, requestedIP)
	if err != nil {
		return nil, err
	}
	ep.Names = sanitizeNames(names)
	m.endpoints[containerID] = append(m.endpoints[containerID], ep)
	return ep, nil
}

// sanitizeNames lowercases, trims, and de-duplicates DNS names.
func sanitizeNames(names []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, n := range names {
		n = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(n, "/")))
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

func (m *Manager) attachLocked(nd *netDef, containerID, ifName string, pid int, requestedIP string) (*Endpoint, error) {
	ip, err := allocate(nd, requestedIP)
	if err != nil {
		return nil, err
	}
	ones, _ := nd.ipnet.Mask.Size()

	br, err := netlink.LinkByName(nd.bridge)
	if err != nil {
		releaseIP(nd, ip)
		return nil, err
	}

	suffix := randHex(6)
	hostName := "veth" + suffix
	peerName := "vethp" + suffix
	veth := &netlink.Veth{LinkAttrs: netlink.LinkAttrs{Name: hostName}, PeerName: peerName}
	if err := netlink.LinkAdd(veth); err != nil {
		releaseIP(nd, ip)
		return nil, fmt.Errorf("create veth: %w", err)
	}
	cleanup := func() {
		if hl, e := netlink.LinkByName(hostName); e == nil {
			_ = netlink.LinkDel(hl)
		}
		releaseIP(nd, ip)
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

	// Only the primary interface (eth0) installs the default route.
	gw := nd.gateway
	setDefault := ifName == "eth0"
	mac, err := configureInNS(nsh, peerName, ifName, ip, ones, gw, setDefault)
	if err != nil {
		cleanup()
		return nil, err
	}

	return &Endpoint{
		ContainerID: containerID,
		NetworkID:   nd.id,
		NetworkName: nd.name,
		IfName:      ifName,
		IP:          ip,
		Gateway:     gw,
		MAC:         mac,
		Mask:        ones,
		HostVeth:    hostName,
	}, nil
}

// DetachNetwork removes a single network attachment from a container.
func (m *Manager) DetachNetwork(containerID, netKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	nd := m.resolve(netKey)
	if nd == nil {
		return fmt.Errorf("network %s not found", netKey)
	}
	eps := m.endpoints[containerID]
	for i, ep := range eps {
		if ep.NetworkID == nd.id {
			m.teardownEndpoint(ep, nd)
			m.endpoints[containerID] = append(eps[:i], eps[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("container %s is not connected to %s", containerID, netKey)
}

func (m *Manager) teardownEndpoint(ep *Endpoint, nd *netDef) {
	for _, px := range ep.proxies {
		px.Close()
	}
	for _, pm := range ep.Ports {
		m.delPortRules(ep.IP, pm)
	}
	if hl, err := netlink.LinkByName(ep.HostVeth); err == nil {
		_ = netlink.LinkDel(hl)
	}
	if nd != nil {
		releaseIP(nd, ep.IP)
	}
}

// PublishPorts installs DNAT rules + a userland proxy mapping host ports to the
// container's primary endpoint.
func (m *Manager) PublishPorts(containerID string, bindings map[string][]PortBinding) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	eps := m.endpoints[containerID]
	if len(eps) == 0 {
		return fmt.Errorf("no endpoint for %s", containerID)
	}
	ep := eps[0]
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

	pre := []string{"-m", "addrtype", "--dst-type", "LOCAL",
		"-p", pm.Proto, "-m", pm.Proto, "--dport", hp, "-j", "DNAT", "--to-destination", dest}
	if pm.HostIP != "" && pm.HostIP != "0.0.0.0" {
		pre = append([]string{"-d", pm.HostIP}, pre...)
	}
	if err := ensureRule("nat", "PREROUTING", pre...); err != nil {
		return err
	}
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

// Detach tears down all of a container's endpoints.
func (m *Manager) Detach(containerID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, ep := range m.endpoints[containerID] {
		m.teardownEndpoint(ep, m.nets[ep.NetworkID])
	}
	delete(m.endpoints, containerID)
}

// Endpoints returns the active endpoints for a container (primary first).
func (m *Manager) Endpoints(containerID string) []*Endpoint {
	m.mu.Lock()
	defer m.mu.Unlock()
	eps := m.endpoints[containerID]
	out := make([]*Endpoint, len(eps))
	copy(out, eps)
	return out
}

// configureInNS renames the peer to ifName, assigns the IP, brings up lo+iface
// and (optionally) installs the default route. Returns the peer MAC.
func configureInNS(nsh netns.NsHandle, peerName, ifName string, ip net.IP, ones int, gw net.IP, setDefault bool) (string, error) {
	h, err := netlink.NewHandleAt(nsh)
	if err != nil {
		return "", err
	}
	defer h.Close()

	peer, err := h.LinkByName(peerName)
	if err != nil {
		return "", err
	}
	if err := h.LinkSetName(peer, ifName); err != nil {
		return "", err
	}
	iface, err := h.LinkByName(ifName)
	if err != nil {
		return "", err
	}
	addr := &netlink.Addr{IPNet: &net.IPNet{IP: ip, Mask: net.CIDRMask(ones, 32)}}
	if err := h.AddrAdd(iface, addr); err != nil && !isExists(err) {
		return "", fmt.Errorf("assign container ip: %w", err)
	}
	if err := h.LinkSetUp(iface); err != nil {
		return "", err
	}
	if lo, e := h.LinkByName("lo"); e == nil {
		_ = h.LinkSetUp(lo)
	}
	if setDefault {
		route := &netlink.Route{LinkIndex: iface.Attrs().Index, Gw: gw}
		if err := h.RouteAdd(route); err != nil && !isExists(err) {
			return "", fmt.Errorf("add default route: %w", err)
		}
	}
	return iface.Attrs().HardwareAddr.String(), nil
}

// --- IPAM helpers ---

func allocate(nd *netDef, requested string) (net.IP, error) {
	if requested != "" {
		ip := net.ParseIP(requested).To4()
		if ip == nil || !nd.ipnet.Contains(ip) {
			return nil, fmt.Errorf("requested ip %q not in subnet", requested)
		}
		if nd.used[ip.String()] {
			return nil, fmt.Errorf("ip %q already allocated", requested)
		}
		nd.used[ip.String()] = true
		return ip, nil
	}
	base := binary.BigEndian.Uint32(nd.ipnet.IP.To4())
	ones, bits := nd.ipnet.Mask.Size()
	size := uint32(1) << uint(bits-ones)
	for off := uint32(2); off < size-1; off++ {
		cand := make(net.IP, 4)
		binary.BigEndian.PutUint32(cand, base+off)
		if !nd.used[cand.String()] {
			nd.used[cand.String()] = true
			return cand, nil
		}
	}
	return nil, fmt.Errorf("no free addresses in %s", nd.ipnet)
}

func releaseIP(nd *netDef, ip net.IP) { delete(nd.used, ip.String()) }

func nextIP(ip net.IP, inc uint32) net.IP {
	v := binary.BigEndian.Uint32(ip.To4()) + inc
	out := make(net.IP, 4)
	binary.BigEndian.PutUint32(out, v)
	return out
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}
