package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/containerd/containerd/v2/core/images"
	"github.com/containerd/containerd/v2/core/remotes/docker"
	"github.com/distribution/reference"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

// dockerHubSearchURL is the legacy-but-current Docker Hub search endpoint that
// `docker search` resolves to for the default registry.
const dockerHubSearchURL = "https://index.docker.io/v1/search"

// SearchImages queries the Docker Hub search API for term and returns up to
// limit results.
func (r *ContainerdRuntime) SearchImages(ctx context.Context, term string, limit int) ([]ImageSearchResult, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	u := fmt.Sprintf("%s?q=%s&n=%d", dockerHubSearchURL, url.QueryEscape(term), limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("registry search: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("registry search: status %d", resp.StatusCode)
	}

	var body struct {
		Results []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			IsOfficial  bool   `json:"is_official"`
			IsAutomated bool   `json:"is_automated"`
			StarCount   int    `json:"star_count"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode search response: %w", err)
	}

	results := make([]ImageSearchResult, 0, len(body.Results))
	for _, x := range body.Results {
		results = append(results, ImageSearchResult{
			Name:        x.Name,
			Description: x.Description,
			IsOfficial:  x.IsOfficial,
			IsAutomated: x.IsAutomated,
			StarCount:   x.StarCount,
		})
	}
	return results, nil
}

// DistributionInspect resolves a remote image reference and returns its manifest
// descriptor plus the platforms it supports (for multi-arch indexes).
func (r *ContainerdRuntime) DistributionInspect(ctx context.Context, ref string) (DistributionInfo, error) {
	named, err := reference.ParseDockerRef(ref)
	if err != nil {
		return DistributionInfo{}, err
	}
	ref = named.String()

	// Empty options let containerd configure the default registry hosts AND the
	// anonymous-token authorizer (overriding Hosts here would drop auth).
	resolver := docker.NewResolver(docker.ResolverOptions{})
	_, desc, err := resolver.Resolve(ctx, ref)
	if err != nil {
		return DistributionInfo{}, fmt.Errorf("resolve %s: %w", ref, err)
	}

	info := DistributionInfo{
		Descriptor: OCIDescriptor{
			MediaType: desc.MediaType,
			Digest:    desc.Digest.String(),
			Size:      desc.Size,
		},
	}

	// Best-effort: fetch a manifest index to enumerate supported platforms.
	if desc.MediaType == images.MediaTypeDockerSchema2ManifestList || desc.MediaType == ocispec.MediaTypeImageIndex {
		if fetcher, ferr := resolver.Fetcher(ctx, ref); ferr == nil {
			if rc, ferr := fetcher.Fetch(ctx, desc); ferr == nil {
				data, _ := io.ReadAll(rc)
				rc.Close()
				var idx ocispec.Index
				if json.Unmarshal(data, &idx) == nil {
					for _, m := range idx.Manifests {
						if m.Platform == nil || m.Platform.Architecture == "unknown" {
							continue
						}
						info.Platforms = append(info.Platforms, OCIPlatform{
							Architecture: m.Platform.Architecture,
							OS:           m.Platform.OS,
							Variant:      m.Platform.Variant,
						})
					}
				}
			}
		}
	}
	return info, nil
}
