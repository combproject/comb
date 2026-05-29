package runtime

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/containerd/containerd/v2/pkg/namespaces"
)

func (r *ContainerdRuntime) Logs(ctx context.Context, id string, opts LogsOptions) (io.ReadCloser, error) {
	ctx = namespaces.WithNamespace(ctx, combNamespace)

	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("container %s not found: %w", id, err)
	}
	info, err := ctr.Info(ctx)
	if err != nil {
		return nil, err
	}
	_ = info

	// containerd stores logs in /run/containerd/io.containerd.runtime.v2.task/comb/<id>/log
	// The exact path depends on containerd configuration.
	logPath := filepath.Join("/run/containerd/io.containerd.runtime.v2.task/comb", id, "log")

	f, err := os.Open(logPath)
	if err != nil {
		// No log file: return empty reader.
		return io.NopCloser(strings.NewReader("")), nil
	}

	if !opts.Follow {
		return f, nil
	}

	// Follow mode: tail the file in a goroutine.
	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		defer f.Close()
		io.Copy(pw, f)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := io.Copy(pw, f); err != nil {
					return
				}
			}
		}
	}()
	return pr, nil
}

func (r *ContainerdRuntime) AttachContainer(ctx context.Context, id string, stdin io.Reader, stdout, stderr io.Writer, stream, logs bool) error {
	ctx = namespaces.WithNamespace(ctx, combNamespace)
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return err
	}
	task, err := ctr.Task(ctx, nil)
	if err != nil {
		return fmt.Errorf("container %s is not running: %w", id, err)
	}
	waitCh, err := task.Wait(ctx)
	if err != nil {
		return err
	}
	select {
	case <-waitCh:
	case <-ctx.Done():
	}
	return nil
}
