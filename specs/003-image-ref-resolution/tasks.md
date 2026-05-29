# Tasks — Feature 003: Image Reference Resolution on Container Create

- [x] **T001** Add `resolveImage` helper to `ContainerdRuntime` (exact ref, then
  normalized Docker ref). FR-001, FR-002.
- [x] **T002** Use `resolveImage` in `CreateContainer`; keep Docker-shaped 404
  for unknown images. FR-003.
- [x] **T003** Add live conformance behavior `containers.create_short_image_ref`
  (create with `Image: "busybox"` → 201). Catalogue + baseline `pass`.
- [x] **T004** Update COMPATIBILITY.md note.
