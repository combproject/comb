package runtime

import (
	"context"
	"io"
	"time"
)

// ContainerState mirrors Docker container states.
type ContainerState string

const (
	StateCreated    ContainerState = "created"
	StateRunning    ContainerState = "running"
	StatePaused     ContainerState = "paused"
	StateRestarting ContainerState = "restarting"
	StateExited     ContainerState = "exited"
	StateDead       ContainerState = "dead"
)

// ContainerConfig is the container creation spec.
type ContainerConfig struct {
	ID           string
	Name         string
	Image        string
	Cmd          []string
	Entrypoint   []string
	Env          []string
	WorkingDir   string
	User         string
	Labels       map[string]string
	ExposedPorts map[string]struct{}
	Tty          bool
	OpenStdin    bool

	// Host config
	Binds          []string
	PortBindings   map[string][]PortBinding
	NetworkMode    string
	RestartPolicy  RestartPolicy
	Resources      Resources
	Privileged     bool
	CapAdd         []string
	CapDrop        []string
	ReadonlyRootfs bool
	Tmpfs          map[string]string
	Sysctls        map[string]string
	ExtraHosts     []string
	DNS            []string
	DNSSearch      []string
	PidMode        string
	UTSMode        string
	IpcMode        string

	// Network
	Hostname string
	Networks map[string]NetworkAttachment

	// Mounts
	Mounts []Mount
}

type PortBinding struct {
	HostIP   string
	HostPort string
}

type RestartPolicy struct {
	Name              string
	MaximumRetryCount int
}

type Resources struct {
	Memory      int64
	MemorySwap  int64
	NanoCPUs    int64
	CPUShares   int64
	CPUPeriod   int64
	CPUQuota    int64
	BlkioWeight uint16
	PidsLimit   *int64
}

type NetworkAttachment struct {
	NetworkID string
	Aliases   []string
	IPAddress string
}

type Mount struct {
	Type     string
	Source   string
	Target   string
	ReadOnly bool
	Options  []string
}

// ContainerInfo is the runtime info for a container.
type ContainerInfo struct {
	ID              string
	Name            string
	Image           string
	ImageID         string
	State           ContainerState
	Status          string
	CreatedAt       time.Time
	StartedAt       time.Time
	FinishedAt      time.Time
	ExitCode        int32
	Pid             int
	RestartCount    int
	Config          *ContainerConfig
	NetworkSettings *NetworkSettings
	Mounts          []MountInfo
	Labels          map[string]string
}

type NetworkSettings struct {
	IPAddress  string
	Gateway    string
	MacAddress string
	Ports      map[string][]PortBinding
	Networks   map[string]EndpointSettings
}

// CreateNetworkRequest is the runtime-level request to create a network.
type CreateNetworkRequest struct {
	Name       string
	Driver     string
	Subnet     string
	Gateway    string
	Internal   bool
	Attachable bool
	Options    map[string]string
	Labels     map[string]string
}

// NetworkSummary is the runtime-level read model for a network.
type NetworkSummary struct {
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
	Containers map[string]NetworkEndpoint
}

// NetworkEndpoint summarizes a container attached to a network.
type NetworkEndpoint struct {
	Name        string
	EndpointID  string
	IPv4Address string
	MacAddress  string
}

type EndpointSettings struct {
	NetworkID  string
	EndpointID string
	Gateway    string
	IPAddress  string
	MacAddress string
	Aliases    []string
}

type MountInfo struct {
	Type        string
	Name        string
	Source      string
	Destination string
	Mode        string
	RW          bool
}

// ExecConfig for creating an exec instance.
type ExecConfig struct {
	ContainerID  string
	Cmd          []string
	User         string
	WorkingDir   string
	Env          []string
	AttachStdin  bool
	AttachStdout bool
	AttachStderr bool
	Tty          bool
	Detach       bool
}

// ExecInfo is returned from CreateExec.
type ExecInfo struct {
	ID          string
	ContainerID string
	Running     bool
	ExitCode    int32
	Pid         int
}

// Stats holds container resource usage.
type Stats struct {
	ContainerID string
	Read        time.Time
	CPUStats    CPUStats
	MemoryStats MemoryStats
	BlkioStats  BlkioStats
	PidsStats   PidsStats
	Networks    map[string]NetworkStats
}

type CPUStats struct {
	TotalUsage       uint64
	SystemUsage      uint64
	OnlineCPUs       int
	PerCPUUsage      []uint64
	ThrottledPeriods uint64
	ThrottledTime    uint64
}

type MemoryStats struct {
	Usage    uint64
	MaxUsage uint64
	Limit    uint64
	Cache    uint64
	Stats    map[string]uint64
}

type BlkioStats struct {
	IoServiceBytesRecursive []BlkioEntry
	IoServicedRecursive     []BlkioEntry
}

type BlkioEntry struct {
	Major uint64
	Minor uint64
	Op    string
	Value uint64
}

type PidsStats struct {
	Current uint64
	Limit   uint64
}

type NetworkStats struct {
	RxBytes   uint64
	RxPackets uint64
	TxBytes   uint64
	TxPackets uint64
}

// Runtime is the interface for container lifecycle operations.
type Runtime interface {
	// Container ops
	CreateContainer(ctx context.Context, cfg *ContainerConfig) (*ContainerInfo, error)
	StartContainer(ctx context.Context, id string) error
	StopContainer(ctx context.Context, id, stopSignal string, timeout *int) error
	KillContainer(ctx context.Context, id, signal string) error
	RestartContainer(ctx context.Context, id string, timeout *int) error
	RemoveContainer(ctx context.Context, id string, force, removeVolumes bool) error
	InspectContainer(ctx context.Context, id string) (*ContainerInfo, error)
	ListContainers(ctx context.Context, all bool, filters map[string][]string) ([]*ContainerInfo, error)
	WaitContainer(ctx context.Context, id, condition string) (<-chan WaitResult, error)
	RenameContainer(ctx context.Context, id, name string) error
	PauseContainer(ctx context.Context, id string) error
	UnpauseContainer(ctx context.Context, id string) error
	ResizeContainerTTY(ctx context.Context, id string, height, width uint) error
	ContainerTop(ctx context.Context, id, psArgs string) ([]string, [][]string, error)

	// Attach / logs
	AttachContainer(ctx context.Context, id string, stdin io.Reader, stdout, stderr io.Writer, stream, logs bool) error
	Logs(ctx context.Context, id string, opts LogsOptions) (io.ReadCloser, error)
	Stats(ctx context.Context, id string, stream bool) (<-chan *Stats, error)

	// Exec
	CreateExec(ctx context.Context, cfg *ExecConfig) (*ExecInfo, error)
	StartExec(ctx context.Context, execID string, stdin io.Reader, stdout, stderr io.Writer) error
	InspectExec(ctx context.Context, execID string) (*ExecInfo, error)
	ResizeExecTTY(ctx context.Context, execID string, height, width uint) error

	// Images
	PullImage(ctx context.Context, ref string, out io.Writer) error
	PushImage(ctx context.Context, ref string, out io.Writer) error
	ListImages(ctx context.Context, filters map[string][]string) ([]*ImageInfo, error)
	InspectImage(ctx context.Context, ref string) (*ImageInfo, error)
	RemoveImage(ctx context.Context, ref string, force, pruneChildren bool) error
	TagImage(ctx context.Context, src, target string) error
	LoadImage(ctx context.Context, r io.Reader, out io.Writer) error
	SaveImage(ctx context.Context, refs []string, w io.Writer) error
	ImageHistory(ctx context.Context, ref string) ([]*ImageHistoryItem, error)
	PruneImages(ctx context.Context, filters map[string][]string) ([]string, uint64, error)
	SearchImages(ctx context.Context, term string, limit int) ([]ImageSearchResult, error)
	DistributionInspect(ctx context.Context, ref string) (DistributionInfo, error)
	CommitContainer(ctx context.Context, containerID, ref, comment, author string) (string, error)
	ExportContainer(ctx context.Context, id string, w io.Writer) error

	CreateNetwork(ctx context.Context, req CreateNetworkRequest) (string, error)
	ListNetworks(ctx context.Context) ([]NetworkSummary, error)
	InspectNetwork(ctx context.Context, key string) (*NetworkSummary, error)
	RemoveNetwork(ctx context.Context, key string) error
	ConnectNetwork(ctx context.Context, netKey, containerID, ipv4 string) error
	DisconnectNetwork(ctx context.Context, netKey, containerID string, force bool) error

	// Archive (docker cp)
	CopyFromContainer(ctx context.Context, id, path string) (io.ReadCloser, ContainerPathStat, error)
	CopyToContainer(ctx context.Context, id, path string, r io.Reader, allowOverwriteDirWithFile bool) error

	// Lifecycle
	Close() error
}

type WaitResult struct {
	ExitCode int64
	Err      error
}

type LogsOptions struct {
	ShowStdout bool
	ShowStderr bool
	Since      string
	Until      string
	Timestamps bool
	Follow     bool
	Tail       string
	Details    bool
}

type ImageInfo struct {
	ID           string
	RepoTags     []string
	RepoDigests  []string
	Size         int64
	VirtualSize  int64
	Created      time.Time
	Labels       map[string]string
	Architecture string
	OS           string
}

// ImageSearchResult is a single hit from a registry search (GET /images/search).
type ImageSearchResult struct {
	Name        string
	Description string
	IsOfficial  bool
	IsAutomated bool
	StarCount   int
}

// DistributionInfo describes a remote image manifest (GET /distribution/{name}/json).
type DistributionInfo struct {
	Descriptor OCIDescriptor
	Platforms  []OCIPlatform
}

type OCIDescriptor struct {
	MediaType string
	Digest    string
	Size      int64
}

type OCIPlatform struct {
	Architecture string
	OS           string
	Variant      string
}

type ImageHistoryItem struct {
	ID        string
	Created   int64
	CreatedBy string
	Tags      []string
	Size      int64
	Comment   string
}

type ContainerPathStat struct {
	Name  string
	Size  int64
	Mode  uint32
	Mtime time.Time
}
