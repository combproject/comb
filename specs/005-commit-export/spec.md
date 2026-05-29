# Feature 005 — Container commit & export

## Summary

Implement two Docker Engine API endpoints that were previously stubs:

- `POST /commit` — create a new image from a container's current filesystem.
- `GET /containers/{id}/export` — stream the container filesystem as a tar
  archive.

Both are part of Marco 2 ("Interatividade e completude da API") in
`docs/ROADMAP.md`.

## Motivation

`docker commit` and `docker export` are baseline workflows used by tooling and
users to snapshot/inspect containers. The previous implementation returned a
fake digest (`sha256:0000`) for commit and `501 Not Implemented` for export,
breaking wire compatibility with the Docker Engine API v1.41 contract.

## User stories

- As a user, when I run `docker commit <container> repo:tag`, comb produces a
  real image whose filesystem includes changes I made inside the container, and
  I can run a new container from it.
- As a user, when I run `docker export <container> > rootfs.tar`, I receive a
  valid tar archive of the container's root filesystem.

## Functional requirements

- **FR-005-001**: `POST /commit?container=<id>&repo=<r>&tag=<t>` returns `201`
  with `{"Id":"sha256:<config-digest>"}`. The new image is registered in the
  image store under the normalized `repo:tag` reference.
- **FR-005-002**: The committed image's filesystem MUST contain the changes made
  in the source container (diff of the container snapshot vs. its parent,
  appended as a new layer to the base image's manifest/config).
- **FR-005-003**: `GET /containers/{id}/export` returns `200` with
  `Content-Type: application/x-tar` and a tar stream of the container rootfs
  that includes files created inside the container.
- **FR-005-004**: Unknown container IDs return `404`.

## Acceptance scenarios

- **TS-005-001** (commit): create+run a container that writes a marker file to
  `/`, commit it to `repo:tag`, run a new container from `repo:tag` that exits
  `42` iff the marker is present. Expect exit `42`.
- **TS-005-002** (export): create+run a container that writes a marker file to
  `/`, export it, and assert the tar stream contains the marker file.

## Out of scope

- Applying `changes` (Cmd/Entrypoint/Env mutations) at commit time.
- Pausing semantics beyond best-effort pause of a running task.
- Exporting device nodes / xattrs with perfect fidelity.

## Architectural considerations

- Commit uses `containerd` primitives: `rootfs.CreateDiff` (snapshot diff →
  layer), content-store writes for the new config + manifest, GC ref labels, a
  lease around the operation, and `ImageService().Create`.
- Export uses `mount.WithReadonlyTempMount` over the snapshot mounts and a
  stdlib `archive/tar` walker.
