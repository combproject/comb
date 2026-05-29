# Feature 003 — Image Reference Resolution on Container Create

## Business Proposition

`docker run busybox` is the most common Docker invocation. Today `comb` only
resolves the **exact** stored image reference, so after `docker pull busybox`
(stored as `docker.io/library/busybox:latest`) a `create` with `Image: "busybox"`
returns `404 no such image`. This breaks stock tooling and `docker compose`,
which routinely use short image names.

## User Story

### US1 (P1) — Run by short name
As a developer, after pulling an image I can create/run a container using its
short name (`busybox`), name+tag (`busybox:1.36`), or fully-qualified ref, and
`comb` resolves it the same way Docker does.

**Acceptance:**
- `POST /containers/create` with `Image: "busybox"` succeeds (201) when
  `docker.io/library/busybox:latest` is present.
- Exact refs, full refs and image IDs keep working.
- A genuinely-absent image still returns a Docker-shaped `404`.

## Functional Requirements

- **FR-001**: Resolve the create image by exact ref first (preserves IDs / full
  refs / stored names).
- **FR-002**: Fall back to the normalized Docker ref (`distribution/reference`
  `ParseDockerRef`) so short names and `name:tag` resolve.
- **FR-003**: Unknown images still produce a Docker-shaped `404`.

## Non-Functional Requirements

- **NFR-001**: No new dependencies (reuse `distribution/reference`).
- **NFR-002**: No wire-contract change.

## Out of Scope

- Resolving short refs on other endpoints (inspect/tag/rm) — follow-up if needed.
