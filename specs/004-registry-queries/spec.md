# Feature 004 — Registry Queries (search + distribution inspect)

## Business Proposition

`docker search` and `docker manifest inspect`/distribution inspect are part of
the stock workflow for discovering and inspecting images before pulling. Today
`comb` stubs both: `GET /images/search` returns `[]` and
`GET /distribution/{name}/json` returns an empty descriptor. This breaks tooling
that expects real results and misreports availability.

## User Stories

### US1 (P1) — Search the registry
As a developer, `GET /images/search?term=busybox` returns matching repositories
from Docker Hub with name, description, official flag and star count.

**Acceptance:** non-empty, Docker-shaped results for a known term; `term`
required (400 otherwise).

### US2 (P1) — Inspect a remote manifest
As a developer/tool, `GET /distribution/{name}/json` returns the real manifest
descriptor (mediaType, digest, size) and the supported platforms for multi-arch
images.

**Acceptance:** `Descriptor.digest` is a real `sha256:` digest; `Platforms`
lists the index entries for a multi-arch image.

## Functional Requirements

- **FR-001**: `SearchImages` queries the default registry (Docker Hub) and maps
  results to Docker's `/images/search` shape.
- **FR-002**: `DistributionInspect` resolves the ref via the containerd Docker
  resolver and returns the real descriptor; for manifest indexes it enumerates
  platforms.
- **FR-003**: Unknown refs return a Docker-shaped `404`; missing `term` → `400`.

## Non-Functional Requirements

- **NFR-001**: Reuse containerd's resolver and `distribution/reference`; no new
  module dependencies.
- **NFR-002**: Logic lives behind the `runtime.Runtime` interface
  (`SearchImages`, `DistributionInspect`); handlers only translate.
- **NFR-003**: Behaviors `images.get_images_search` and
  `images.get_distribution_name_json` move `fail` → `pass`, verified live.

## Out of Scope

- Private-registry auth/credentials and registry mirrors configuration.
- Full-path repo names with slashes on the `/distribution/{name}/json` route
  (pre-existing single-segment routing limitation).
