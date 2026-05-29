package runtime

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/content"
	"github.com/containerd/containerd/v2/core/diff"
	"github.com/containerd/containerd/v2/core/images"
	"github.com/containerd/containerd/v2/core/mount"
	"github.com/containerd/containerd/v2/pkg/labels"
	"github.com/containerd/containerd/v2/pkg/rootfs"
	"github.com/containerd/platforms"
	"github.com/distribution/reference"
	"github.com/opencontainers/go-digest"
	imgspec "github.com/opencontainers/image-spec/specs-go"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

// CommitContainer creates a new image from a container's current filesystem by
// diffing its snapshot against the parent, appending the diff as a new layer to
// the base image's manifest/config, and registering the result under ref.
// Returns the new image ID (config digest).
func (r *ContainerdRuntime) CommitContainer(ctx context.Context, containerID, ref, comment, author string) (string, error) {
	ctx = r.ctx(ctx)
	ctx, done, err := r.client.WithLease(ctx)
	if err != nil {
		return "", err
	}
	defer done(ctx)

	ctr, err := r.client.LoadContainer(ctx, containerID)
	if err != nil {
		return "", fmt.Errorf("container %s not found: %w", containerID, err)
	}
	info, err := ctr.Info(ctx)
	if err != nil {
		return "", err
	}
	img, err := ctr.Image(ctx)
	if err != nil {
		return "", fmt.Errorf("container image: %w", err)
	}

	cs := r.client.ContentStore()
	sn := r.client.SnapshotService(info.Snapshotter)
	differ := r.client.DiffService()
	platform := platforms.Default()

	baseManifest, err := images.Manifest(ctx, cs, img.Target(), platform)
	if err != nil {
		return "", fmt.Errorf("read base manifest: %w", err)
	}
	configBlob, err := content.ReadBlob(ctx, cs, baseManifest.Config)
	if err != nil {
		return "", fmt.Errorf("read base config: %w", err)
	}
	var ociConfig ocispec.Image
	if err := json.Unmarshal(configBlob, &ociConfig); err != nil {
		return "", fmt.Errorf("unmarshal base config: %w", err)
	}

	// Pause a running task so the snapshot is consistent (best-effort).
	if task, terr := ctr.Task(ctx, nil); terr == nil {
		if st, _ := task.Status(ctx); st.Status == client.Running {
			if task.Pause(ctx) == nil {
				defer task.Resume(ctx)
			}
		}
	}

	layerDesc, err := rootfs.CreateDiff(ctx, info.SnapshotKey, sn, differ,
		diff.WithMediaType(ocispec.MediaTypeImageLayerGzip),
		diff.WithReference("comb-commit-"+containerID))
	if err != nil {
		return "", fmt.Errorf("create diff: %w", err)
	}
	// The walking differ records the uncompressed (diffID) digest as a content
	// label on the layer blob rather than in the descriptor annotations.
	diffID := layerDesc.Annotations[labels.LabelUncompressed]
	if diffID == "" {
		if li, ierr := cs.Info(ctx, layerDesc.Digest); ierr == nil {
			diffID = li.Labels[labels.LabelUncompressed]
		}
	}
	if diffID == "" {
		return "", fmt.Errorf("diff layer missing uncompressed digest")
	}

	now := time.Now()
	ociConfig.RootFS.DiffIDs = append(ociConfig.RootFS.DiffIDs, digest.Digest(diffID))
	ociConfig.History = append(ociConfig.History, ocispec.History{
		Created:   &now,
		CreatedBy: "comb commit",
		Author:    author,
		Comment:   comment,
	})
	ociConfig.Created = &now

	newConfigBytes, err := json.Marshal(ociConfig)
	if err != nil {
		return "", err
	}
	newConfigDesc := ocispec.Descriptor{
		MediaType: ocispec.MediaTypeImageConfig,
		Digest:    digest.FromBytes(newConfigBytes),
		Size:      int64(len(newConfigBytes)),
	}
	if err := content.WriteBlob(ctx, cs, "comb-commit-config-"+containerID,
		bytes.NewReader(newConfigBytes), newConfigDesc); err != nil {
		return "", fmt.Errorf("write config: %w", err)
	}

	newManifest := ocispec.Manifest{
		Versioned: imgspec.Versioned{SchemaVersion: 2},
		MediaType: ocispec.MediaTypeImageManifest,
		Config:    newConfigDesc,
		Layers:    append(baseManifest.Layers, layerDesc),
	}
	newManifestBytes, err := json.Marshal(newManifest)
	if err != nil {
		return "", err
	}
	newManifestDesc := ocispec.Descriptor{
		MediaType: ocispec.MediaTypeImageManifest,
		Digest:    digest.FromBytes(newManifestBytes),
		Size:      int64(len(newManifestBytes)),
		Platform: &ocispec.Platform{
			OS:           ociConfig.OS,
			Architecture: ociConfig.Architecture,
		},
	}
	// GC labels so the manifest keeps its config + layers alive.
	gcLabels := map[string]string{
		"containerd.io/gc.ref.content.config": newConfigDesc.Digest.String(),
	}
	for i, l := range newManifest.Layers {
		gcLabels[fmt.Sprintf("containerd.io/gc.ref.content.l.%d", i)] = l.Digest.String()
	}
	if err := content.WriteBlob(ctx, cs, "comb-commit-manifest-"+containerID,
		bytes.NewReader(newManifestBytes), newManifestDesc, content.WithLabels(gcLabels)); err != nil {
		return "", fmt.Errorf("write manifest: %w", err)
	}

	name := ref
	if name == "" {
		name = newManifestDesc.Digest.String()
	} else if named, perr := reference.ParseDockerRef(name); perr == nil {
		name = named.String()
	}

	is := r.client.ImageService()
	newImage := images.Image{Name: name, Target: newManifestDesc, CreatedAt: now, UpdatedAt: now}
	if _, err := is.Create(ctx, newImage); err != nil {
		// Replace an existing tag of the same name.
		if _, uerr := is.Update(ctx, newImage); uerr != nil {
			return "", fmt.Errorf("create image %s: %w", name, err)
		}
	}

	// Unpack so the new image is immediately runnable.
	if ni, err := r.client.GetImage(ctx, name); err == nil {
		_ = ni.Unpack(ctx, info.Snapshotter)
	}

	return newConfigDesc.Digest.String(), nil
}

// ExportContainer streams the container's filesystem as a tar archive
// (docker export).
func (r *ContainerdRuntime) ExportContainer(ctx context.Context, id string, w io.Writer) error {
	ctx = r.ctx(ctx)
	ctr, err := r.client.LoadContainer(ctx, id)
	if err != nil {
		return fmt.Errorf("container %s not found: %w", id, err)
	}
	info, err := ctr.Info(ctx)
	if err != nil {
		return err
	}
	sn := r.client.SnapshotService(info.Snapshotter)
	mounts, err := sn.Mounts(ctx, info.SnapshotKey)
	if err != nil {
		return fmt.Errorf("snapshot mounts: %w", err)
	}
	return mount.WithReadonlyTempMount(ctx, mounts, func(root string) error {
		return tarDir(root, w)
	})
}

// tarDir writes the directory tree rooted at root as a tar stream.
func tarDir(root string, w io.Writer) error {
	tw := tar.NewWriter(w)
	defer tw.Close()
	return filepath.Walk(root, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		var link string
		if fi.Mode()&os.ModeSymlink != 0 {
			if link, err = os.Readlink(path); err != nil {
				return err
			}
		}
		hdr, err := tar.FileInfoHeader(fi, link)
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if fi.IsDir() {
			hdr.Name += "/"
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if fi.Mode().IsRegular() {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			_, err = io.Copy(tw, f)
			f.Close()
			if err != nil {
				return err
			}
		}
		return nil
	})
}
