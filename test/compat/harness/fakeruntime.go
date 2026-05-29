package harness

import (
	"context"
	"errors"
	"io"

	"github.com/combproject/comb/internal/runtime"
)

// fakeRuntime is a deterministic, no-containerd implementation of
// runtime.Runtime used in mock mode. It returns empty lists and Docker-shaped
// "not found" errors so the API layer's status/error mapping can be asserted
// without a real backend. Behaviors that require real execution are not
// exercised in mock mode (the tests report Status "env" instead).
type fakeRuntime struct{}

func notFound(kind string) error { return errors.New("no such " + kind) }

var errMock = errors.New("not available in mock runtime")

func (fakeRuntime) CreateContainer(_ context.Context, cfg *runtime.ContainerConfig) (*runtime.ContainerInfo, error) {
	return &runtime.ContainerInfo{ID: "mock0000000000000000000000000000000000000000000000000000000000000", Name: cfg.Name, Image: cfg.Image, State: runtime.StateCreated, Config: cfg}, nil
}
func (fakeRuntime) StartContainer(context.Context, string) error              { return errMock }
func (fakeRuntime) StopContainer(context.Context, string, string, *int) error { return errMock }
func (fakeRuntime) KillContainer(context.Context, string, string) error       { return errMock }
func (fakeRuntime) RestartContainer(context.Context, string, *int) error      { return errMock }
func (fakeRuntime) RemoveContainer(context.Context, string, bool, bool) error {
	return notFound("container")
}
func (fakeRuntime) InspectContainer(context.Context, string) (*runtime.ContainerInfo, error) {
	return nil, notFound("container")
}
func (fakeRuntime) ListContainers(context.Context, bool, map[string][]string) ([]*runtime.ContainerInfo, error) {
	return []*runtime.ContainerInfo{}, nil
}
func (fakeRuntime) WaitContainer(context.Context, string, string) (<-chan runtime.WaitResult, error) {
	return nil, notFound("container")
}
func (fakeRuntime) RenameContainer(context.Context, string, string) error {
	return notFound("container")
}
func (fakeRuntime) PauseContainer(context.Context, string) error   { return notFound("container") }
func (fakeRuntime) UnpauseContainer(context.Context, string) error { return notFound("container") }
func (fakeRuntime) ResizeContainerTTY(context.Context, string, uint, uint) error {
	return notFound("container")
}
func (fakeRuntime) ContainerTop(context.Context, string, string) ([]string, [][]string, error) {
	return nil, nil, notFound("container")
}
func (fakeRuntime) AttachContainer(context.Context, string, io.Reader, io.Writer, io.Writer, bool, bool) error {
	return notFound("container")
}
func (fakeRuntime) Logs(context.Context, string, runtime.LogsOptions) (io.ReadCloser, error) {
	return nil, notFound("container")
}
func (fakeRuntime) Stats(context.Context, string, bool) (<-chan *runtime.Stats, error) {
	return nil, notFound("container")
}
func (fakeRuntime) CreateExec(context.Context, *runtime.ExecConfig) (*runtime.ExecInfo, error) {
	return nil, notFound("container")
}
func (fakeRuntime) StartExec(context.Context, string, io.Reader, io.Writer, io.Writer) error {
	return notFound("exec")
}
func (fakeRuntime) InspectExec(context.Context, string) (*runtime.ExecInfo, error) {
	return nil, notFound("exec")
}
func (fakeRuntime) ResizeExecTTY(context.Context, string, uint, uint) error { return notFound("exec") }
func (fakeRuntime) PullImage(context.Context, string, io.Writer) error      { return errMock }
func (fakeRuntime) PushImage(context.Context, string, io.Writer) error      { return errMock }
func (fakeRuntime) SearchImages(context.Context, string, int) ([]runtime.ImageSearchResult, error) {
	return nil, errMock
}
func (fakeRuntime) DistributionInspect(context.Context, string) (runtime.DistributionInfo, error) {
	return runtime.DistributionInfo{}, errMock
}
func (fakeRuntime) CommitContainer(context.Context, string, string, string, string) (string, error) {
	return "", errMock
}
func (fakeRuntime) ExportContainer(context.Context, string, io.Writer) error { return errMock }
func (fakeRuntime) ListImages(context.Context, map[string][]string) ([]*runtime.ImageInfo, error) {
	return []*runtime.ImageInfo{}, nil
}
func (fakeRuntime) InspectImage(context.Context, string) (*runtime.ImageInfo, error) {
	return nil, notFound("image")
}
func (fakeRuntime) RemoveImage(context.Context, string, bool, bool) error { return notFound("image") }
func (fakeRuntime) TagImage(context.Context, string, string) error        { return notFound("image") }
func (fakeRuntime) LoadImage(context.Context, io.Reader, io.Writer) error { return errMock }
func (fakeRuntime) SaveImage(context.Context, []string, io.Writer) error  { return notFound("image") }
func (fakeRuntime) ImageHistory(context.Context, string) ([]*runtime.ImageHistoryItem, error) {
	return nil, notFound("image")
}
func (fakeRuntime) PruneImages(context.Context, map[string][]string) ([]string, uint64, error) {
	return []string{}, 0, nil
}
func (fakeRuntime) CopyFromContainer(context.Context, string, string) (io.ReadCloser, runtime.ContainerPathStat, error) {
	return nil, runtime.ContainerPathStat{}, notFound("container")
}
func (fakeRuntime) CopyToContainer(context.Context, string, string, io.Reader, bool) error {
	return notFound("container")
}
func (fakeRuntime) CreateNetwork(context.Context, runtime.CreateNetworkRequest) (string, error) {
	return "", errMock
}
func (fakeRuntime) ListNetworks(context.Context) ([]runtime.NetworkSummary, error) {
	return []runtime.NetworkSummary{
		{ID: "bridge", Name: "bridge", Driver: "bridge", Scope: "local"},
		{ID: "host", Name: "host", Driver: "host", Scope: "local"},
		{ID: "none", Name: "none", Driver: "null", Scope: "local"},
	}, nil
}
func (fakeRuntime) InspectNetwork(_ context.Context, key string) (*runtime.NetworkSummary, error) {
	switch key {
	case "bridge", "host", "none":
		return &runtime.NetworkSummary{ID: key, Name: key, Driver: "bridge", Scope: "local"}, nil
	}
	return nil, notFound("network")
}
func (fakeRuntime) RemoveNetwork(context.Context, string) error { return notFound("network") }
func (fakeRuntime) ConnectNetwork(context.Context, string, string, string) error {
	return errMock
}
func (fakeRuntime) DisconnectNetwork(context.Context, string, string, bool) error {
	return errMock
}
func (fakeRuntime) Close() error { return nil }
