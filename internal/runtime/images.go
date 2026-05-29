package runtime

import (
	"context"
	"fmt"
	"io"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/images/archive"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/platforms"
	"github.com/distribution/reference"
)

func (r *ContainerdRuntime) PullImage(ctx context.Context, ref string, out io.Writer) error {
	ctx = namespaces.WithNamespace(ctx, combNamespace)

	// Normalize so short refs ("busybox", "busybox:1.36") and tag-less refs
	// become fully-qualified ("docker.io/library/busybox:latest") — containerd's
	// resolver requires an explicit tag or digest.
	named, err := reference.ParseDockerRef(ref)
	if err != nil {
		return fmt.Errorf("parse image ref %q: %w", ref, err)
	}
	ref = named.String()

	if out != nil {
		fmt.Fprintf(out, `{"status":"Pulling %s"}`+"\n", ref)
	}
	_, err = r.client.Pull(ctx, ref, client.WithPullUnpack)
	if err != nil {
		return fmt.Errorf("pull %s: %w", ref, err)
	}
	if out != nil {
		fmt.Fprintf(out, `{"status":"Pull complete"}`+"\n")
	}
	return nil
}

func (r *ContainerdRuntime) PushImage(ctx context.Context, ref string, out io.Writer) error {
	ctx = namespaces.WithNamespace(ctx, combNamespace)
	img, err := r.client.GetImage(ctx, ref)
	if err != nil {
		return fmt.Errorf("image %s not found: %w", ref, err)
	}
	if out != nil {
		fmt.Fprintf(out, `{"status":"Pushing %s"}`+"\n", ref)
	}
	if err := r.client.Push(ctx, ref, img.Target()); err != nil {
		return fmt.Errorf("push %s: %w", ref, err)
	}
	if out != nil {
		fmt.Fprintf(out, `{"status":"Push complete"}`+"\n")
	}
	return nil
}

func (r *ContainerdRuntime) ListImages(ctx context.Context, filters map[string][]string) ([]*ImageInfo, error) {
	ctx = namespaces.WithNamespace(ctx, combNamespace)
	imgs, err := r.client.ListImages(ctx)
	if err != nil {
		return nil, err
	}
	var result []*ImageInfo
	for _, img := range imgs {
		info, err := r.imageToInfo(ctx, img)
		if err != nil {
			continue
		}
		result = append(result, info)
	}
	return result, nil
}

func (r *ContainerdRuntime) InspectImage(ctx context.Context, ref string) (*ImageInfo, error) {
	ctx = namespaces.WithNamespace(ctx, combNamespace)
	img, err := r.client.GetImage(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("image %s not found: %w", ref, err)
	}
	return r.imageToInfo(ctx, img)
}

func (r *ContainerdRuntime) imageToInfo(ctx context.Context, img client.Image) (*ImageInfo, error) {
	size, err := img.Size(ctx)
	if err != nil {
		size = 0
	}

	configDesc, err := img.Config(ctx)
	if err != nil {
		return nil, err
	}
	imageID := "sha256:" + configDesc.Digest.Hex()
	labels := img.Labels()

	return &ImageInfo{
		ID:       imageID,
		RepoTags: []string{img.Name()},
		Size:     size,
		Created:  img.Metadata().CreatedAt,
		Labels:   labels,
	}, nil
}

func (r *ContainerdRuntime) RemoveImage(ctx context.Context, ref string, force, pruneChildren bool) error {
	ctx = namespaces.WithNamespace(ctx, combNamespace)
	return r.client.ImageService().Delete(ctx, ref)
}

func (r *ContainerdRuntime) TagImage(ctx context.Context, src, target string) error {
	ctx = namespaces.WithNamespace(ctx, combNamespace)
	img, err := r.client.GetImage(ctx, src)
	if err != nil {
		return fmt.Errorf("source image %s not found: %w", src, err)
	}
	imgMeta := img.Metadata()
	imgMeta.Name = target
	_, err = r.client.ImageService().Create(ctx, imgMeta)
	return err
}

func (r *ContainerdRuntime) LoadImage(ctx context.Context, rd io.Reader, out io.Writer) error {
	ctx = namespaces.WithNamespace(ctx, combNamespace)
	imgs, err := r.client.Import(ctx, rd)
	if err != nil {
		return err
	}
	if out != nil {
		for _, img := range imgs {
			fmt.Fprintf(out, `{"stream":"Loaded image: %s\n"}`+"\n", img.Name)
		}
	}
	return nil
}

func (r *ContainerdRuntime) SaveImage(ctx context.Context, refs []string, w io.Writer) error {
	ctx = namespaces.WithNamespace(ctx, combNamespace)
	is := r.client.ImageService()
	cs := r.client.ContentStore()

	var opts []archive.ExportOpt
	for _, ref := range refs {
		opts = append(opts, archive.WithImage(is, ref))
	}
	return archive.Export(ctx, cs, w, opts...)
}

func (r *ContainerdRuntime) ImageHistory(ctx context.Context, ref string) ([]*ImageHistoryItem, error) {
	ctx = namespaces.WithNamespace(ctx, combNamespace)
	img, err := r.client.GetImage(ctx, ref)
	if err != nil {
		return nil, err
	}
	return []*ImageHistoryItem{
		{
			ID:      img.Name(),
			Created: img.Metadata().CreatedAt.Unix(),
			Tags:    []string{img.Name()},
		},
	}, nil
}

func (r *ContainerdRuntime) PruneImages(ctx context.Context, filters map[string][]string) ([]string, uint64, error) {
	ctx = namespaces.WithNamespace(ctx, combNamespace)
	imgs, err := r.client.ListImages(ctx)
	if err != nil {
		return nil, 0, err
	}

	ctrs, _ := r.client.Containers(ctx)
	used := make(map[string]bool)
	for _, ctr := range ctrs {
		info, _ := ctr.Info(ctx)
		used[info.Image] = true
	}

	var deleted []string
	var freed uint64
	for _, img := range imgs {
		if used[img.Name()] {
			continue
		}
		size, _ := img.Size(ctx)
		if err := r.client.ImageService().Delete(ctx, img.Name()); err == nil {
			deleted = append(deleted, img.Name())
			freed += uint64(size)
		}
	}
	return deleted, freed, nil
}

// ensure platforms import is used
var _ = platforms.DefaultSpec
