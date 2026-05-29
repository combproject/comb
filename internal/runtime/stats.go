package runtime

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/containerd/cgroups/v3/cgroup2"
	"github.com/containerd/containerd/v2/pkg/namespaces"
)

func (r *ContainerdRuntime) Stats(ctx context.Context, id string, stream bool) (<-chan *Stats, error) {
	ctx = namespaces.WithNamespace(ctx, combNamespace)

	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("container %s not found: %w", id, err)
	}
	task, err := ctr.Task(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("container %s is not running: %w", id, err)
	}
	pid := int(task.Pid())

	ch := make(chan *Stats, 4)

	collect := func() *Stats {
		s := &Stats{
			ContainerID: id,
			Read:        time.Now(),
		}

		// Try cgroupv2.
		cgPath, err := cgroup2.PidGroupPath(pid)
		if err == nil {
			mgr, err := cgroup2.Load(cgPath)
			if err == nil {
				metrics, err := mgr.Stat()
				if err == nil {
					if metrics.CPU != nil {
						s.CPUStats.TotalUsage = metrics.CPU.UsageUsec * 1000
						s.CPUStats.ThrottledPeriods = metrics.CPU.NrThrottled
						s.CPUStats.ThrottledTime = metrics.CPU.ThrottledUsec
					}
					if metrics.Memory != nil {
						s.MemoryStats.Usage = metrics.Memory.Usage
						s.MemoryStats.Limit = metrics.Memory.UsageLimit
					}
					if metrics.Pids != nil {
						s.PidsStats.Current = metrics.Pids.Current
						s.PidsStats.Limit = metrics.Pids.Limit
					}
				}
			}
		} else {
			// Fallback: read from /proc/<pid>/stat directly.
			s.CPUStats.TotalUsage = readProcCPU(pid)
			s.MemoryStats.Usage = readProcMem(pid)
		}
		return s
	}

	go func() {
		defer close(ch)
		ch <- collect()
		if !stream {
			return
		}
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s := collect()
				select {
				case ch <- s:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return ch, nil
}

func readProcCPU(pid int) uint64 {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) < 15 {
		return 0
	}
	utime, _ := strconv.ParseUint(fields[13], 10, 64)
	stime, _ := strconv.ParseUint(fields[14], 10, 64)
	return (utime + stime) * 10000000 // ticks to nanoseconds (approx)
}

func readProcMem(pid int) uint64 {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				v, _ := strconv.ParseUint(fields[1], 10, 64)
				return v * 1024
			}
		}
	}
	return 0
}
