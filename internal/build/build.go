package build

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/moby/buildkit/client"
)

// Options maps the Docker build query parameters to BuildKit SolveOpt.
type Options struct {
	// ContextDir is the unpacked build-context directory.
	ContextDir string
	// Tags are the image names to tag the result with (from ?t= params).
	Tags []string
	// Dockerfile path relative to the context (default: "Dockerfile").
	Dockerfile string
	// Target stage (--target).
	Target string
	// BuildArgs are --build-arg KEY=VALUE pairs.
	BuildArgs map[string]string
	// NoCache disables layer cache.
	NoCache bool
	// Platform override (e.g. "linux/amd64").
	Platform string
}

// Build runs a Dockerfile build and streams Docker-format progress to w.
// On success the built image is stored in the containerd namespace used by
// the worker (shared with the combd runtime).
func (b *Builder) Build(ctx context.Context, opts Options, w io.Writer) error {
	if opts.Dockerfile == "" {
		opts.Dockerfile = "Dockerfile"
	}

	// Write initial "Sending build context" line.
	fmt.Fprintf(w, `{"status":"Sending build context to Docker daemon"}`+"\n")

	frontendAttrs := map[string]string{
		"filename": opts.Dockerfile,
	}
	if opts.Target != "" {
		frontendAttrs["target"] = opts.Target
	}
	if opts.NoCache {
		frontendAttrs["no-cache"] = ""
	}
	if opts.Platform != "" {
		frontendAttrs["platform"] = opts.Platform
	}
	for k, v := range opts.BuildArgs {
		frontendAttrs["build-arg:"+k] = v
	}

	// Tag attribute: comma-separated list of image names.
	if len(opts.Tags) > 0 {
		frontendAttrs["image-name"] = opts.Tags[0]
		for _, t := range opts.Tags[1:] {
			frontendAttrs["image-name"] += "," + t
		}
	}

	exports := []client.ExportEntry{}
	if len(opts.Tags) > 0 {
		exports = append(exports, client.ExportEntry{
			Type: client.ExporterImage,
			Attrs: map[string]string{
				"name": joinTags(opts.Tags),
				"push": "false",
			},
		})
	}

	solveOpt := client.SolveOpt{
		Frontend:      "dockerfile.v0",
		FrontendAttrs: frontendAttrs,
		LocalDirs: map[string]string{
			"context":    opts.ContextDir,
			"dockerfile": opts.ContextDir,
		},
		Exports: exports,
	}

	statusCh := make(chan *client.SolveStatus)
	errCh := make(chan error, 1)
	go func() {
		_, err := b.client.Solve(ctx, nil, solveOpt, statusCh)
		errCh <- err
	}()

	if err := StreamDockerProgress(statusCh, w); err != nil {
		return err
	}
	if err := <-errCh; err != nil {
		return fmt.Errorf("build failed: %w", err)
	}

	// Emit Docker-compatible success line.
	if len(opts.Tags) > 0 {
		for _, tag := range opts.Tags {
			fmt.Fprintf(w, `{"stream":"Successfully tagged %s\n"}`+"\n", tag)
		}
	}
	return nil
}

func joinTags(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	out := tags[0]
	for _, t := range tags[1:] {
		out += "," + t
	}
	return out
}

// UnpackContext untars a Docker build context from r into a temp directory.
// The caller is responsible for removing the directory.
func UnpackContext(r io.Reader) (string, error) {
	dir, err := os.MkdirTemp("", "comb-build-ctx-*")
	if err != nil {
		return "", err
	}
	if err := untar(r, dir); err != nil {
		os.RemoveAll(dir)
		return "", fmt.Errorf("unpack build context: %w", err)
	}
	return dir, nil
}
