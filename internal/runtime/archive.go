package runtime

import (
	"archive/tar"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/containerd/containerd/v2/pkg/namespaces"
)

func (r *ContainerdRuntime) CopyFromContainer(ctx context.Context, id, path string) (io.ReadCloser, ContainerPathStat, error) {
	ctx = namespaces.WithNamespace(ctx, combNamespace)
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return nil, ContainerPathStat{}, fmt.Errorf("container %s not found: %w", id, err)
	}

	task, err := ctr.Task(ctx, nil)
	if err != nil {
		return nil, ContainerPathStat{}, fmt.Errorf("container %s not running: %w", id, err)
	}

	// Resolve the path via /proc/<pid>/root
	pid := task.Pid()
	hostPath := filepath.Join("/proc", fmt.Sprintf("%d", pid), "root", filepath.Clean(path))

	fi, err := os.Lstat(hostPath)
	if err != nil {
		return nil, ContainerPathStat{}, fmt.Errorf("path %s not found in container: %w", path, err)
	}

	stat := ContainerPathStat{
		Name:  fi.Name(),
		Size:  fi.Size(),
		Mode:  uint32(fi.Mode()),
		Mtime: fi.ModTime(),
	}

	pr, pw := io.Pipe()
	go func() {
		tw := tar.NewWriter(pw)
		defer pw.CloseWithError(tw.Close())
		writeToTar(tw, hostPath, filepath.Base(path))
	}()

	return pr, stat, nil
}

func writeToTar(tw *tar.Writer, hostPath, archiveName string) error {
	fi, err := os.Lstat(hostPath)
	if err != nil {
		return err
	}
	hdr := &tar.Header{
		Name:    archiveName,
		Size:    fi.Size(),
		Mode:    int64(fi.Mode()),
		ModTime: fi.ModTime(),
	}
	if fi.IsDir() {
		hdr.Typeflag = tar.TypeDir
		hdr.Name += "/"
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		entries, _ := os.ReadDir(hostPath)
		for _, e := range entries {
			writeToTar(tw, filepath.Join(hostPath, e.Name()), filepath.Join(archiveName, e.Name()))
		}
		return nil
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	f, err := os.Open(hostPath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(tw, f)
	return err
}

func (r *ContainerdRuntime) CopyToContainer(ctx context.Context, id, path string, rd io.Reader, allowOverwriteDirWithFile bool) error {
	ctx = namespaces.WithNamespace(ctx, combNamespace)
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return fmt.Errorf("container %s not found: %w", id, err)
	}
	task, err := ctr.Task(ctx, nil)
	if err != nil {
		return fmt.Errorf("container %s not running: %w", id, err)
	}
	pid := task.Pid()
	hostDest := filepath.Join("/proc", fmt.Sprintf("%d", pid), "root", filepath.Clean(path))

	tr := tar.NewReader(rd)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		target := filepath.Join(hostDest, hdr.Name)
		switch hdr.Typeflag {
		case tar.TypeDir:
			os.MkdirAll(target, os.FileMode(hdr.Mode))
		default:
			os.MkdirAll(filepath.Dir(target), 0755)
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode))
			if err != nil {
				return err
			}
			_, err = io.Copy(f, tr)
			f.Close()
			if err != nil {
				return err
			}
			os.Chtimes(target, time.Now(), hdr.ModTime)
		}
	}
	return nil
}
