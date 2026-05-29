// Package store defines the authoritative cluster state types persisted in Raft.
package store

import "time"

// NodeState represents a node's cluster membership status.
type NodeState string

const (
	NodeStateActive   NodeState = "active"
	NodeStateDraining NodeState = "draining"
	NodeStateDown     NodeState = "down"
)

// TaskState is the lifecycle state of a scheduled task.
type TaskState string

const (
	TaskStatePending  TaskState = "pending"
	TaskStateAssigned TaskState = "assigned"
	TaskStateRunning  TaskState = "running"
	TaskStateFailed   TaskState = "failed"
	TaskStateComplete TaskState = "complete"
)

// ServiceMode controls how many replicas are maintained.
type ServiceMode string

const (
	ServiceModeReplicated ServiceMode = "replicated"
	ServiceModeGlobal     ServiceMode = "global"
)

// NodeSpec is the authoritative cluster record for a combd node.
type NodeSpec struct {
	ID         string            `json:"id"`
	Hostname   string            `json:"hostname"`
	APIAddr    string            `json:"api_addr"`    // host:port or unix socket
	GossipAddr string            `json:"gossip_addr"` // host:port for memberlist
	Labels     map[string]string `json:"labels,omitempty"`
	State      NodeState         `json:"state"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

// Resources describes CPU/memory capacity or reservation.
type Resources struct {
	NanoCPUs    int64 `json:"nano_cpus,omitempty"` // 1e9 = 1 CPU
	MemoryBytes int64 `json:"memory_bytes,omitempty"`
}

// PortBinding maps a container port to a host port.
type PortBinding struct {
	Protocol      string `json:"protocol"` // tcp/udp
	TargetPort    uint32 `json:"target_port"`
	PublishedPort uint32 `json:"published_port,omitempty"`
}

// Mount describes a volume or bind mount inside a container.
type Mount struct {
	Type     string `json:"type"` // bind/volume/tmpfs
	Source   string `json:"source"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"read_only,omitempty"`
}

// ServiceSpec is stored in Raft and describes the desired state of a service.
type ServiceSpec struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Image       string            `json:"image"`
	Mode        ServiceMode       `json:"mode"`
	Replicas    uint64            `json:"replicas"` // only used when Mode==replicated
	Env         []string          `json:"env,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
	Constraints []string          `json:"constraints,omitempty"` // "node.labels.key==val"
	Ports       []PortBinding     `json:"ports,omitempty"`
	Mounts      []Mount           `json:"mounts,omitempty"`
	Resources   struct {
		Limits       Resources `json:"limits,omitempty"`
		Reservations Resources `json:"reservations,omitempty"`
	} `json:"resources,omitempty"`
	Networks  []string  `json:"networks,omitempty"`
	Command   []string  `json:"command,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
	CreatedAt time.Time `json:"created_at"`
}

// TaskPlacement is a committed assignment of one service replica to one node.
type TaskPlacement struct {
	ID          string    `json:"id"`
	ServiceID   string    `json:"service_id"`
	ServiceName string    `json:"service_name"`
	NodeID      string    `json:"node_id"`
	Slot        uint64    `json:"slot"` // replica index
	ContainerID string    `json:"container_id,omitempty"`
	State       TaskState `json:"state"`
	Error       string    `json:"error,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
	CreatedAt   time.Time `json:"created_at"`
}

// NetworkSpec is the cluster-wide definition of an overlay network.
type NetworkSpec struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Driver    string            `json:"driver"` // overlay/bridge
	Subnet    string            `json:"subnet"` // CIDR
	Gateway   string            `json:"gateway"`
	Labels    map[string]string `json:"labels,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
}

// IPAMAllocation records an IP address assigned to a container/task.
type IPAMAllocation struct {
	ID          string `json:"id"`
	NetworkID   string `json:"network_id"`
	ContainerID string `json:"container_id"`
	IPAddress   string `json:"ip_address"`
	Subnet      string `json:"subnet"`
}

// ClusterState is the full state held in the Raft FSM.
type ClusterState struct {
	Nodes    map[string]*NodeSpec       `json:"nodes"`
	Services map[string]*ServiceSpec    `json:"services"`
	Tasks    map[string]*TaskPlacement  `json:"tasks"`
	Networks map[string]*NetworkSpec    `json:"networks"`
	IPAM     map[string]*IPAMAllocation `json:"ipam"`
}

// NewClusterState returns an initialised empty state.
func NewClusterState() *ClusterState {
	return &ClusterState{
		Nodes:    make(map[string]*NodeSpec),
		Services: make(map[string]*ServiceSpec),
		Tasks:    make(map[string]*TaskPlacement),
		Networks: make(map[string]*NetworkSpec),
		IPAM:     make(map[string]*IPAMAllocation),
	}
}
