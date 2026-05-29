# Tasks — Feature 002: Named Volume Mounts

## Phase 1 — Resolve + apply named volumes (handler)

- [x] **T001** Add `Mounts` to the decoded `HostConfig` in `CreateContainer`.
  - **What**: Parse `[]{Type, Source, Target, ReadOnly}`.
  - **Why**: FR-001 — `--mount type=volume` path is currently ignored.
  - **Acceptance**: A create body with `Mounts` is decoded without error.

- [x] **T002** Add `resolveVolumeSource` + auto-create helper.
  - **What**: Map a non-absolute source to a named volume's `_data` mountpoint,
    creating the volume if missing.
  - **Why**: FR-002, FR-003.
  - **Acceptance**: Unit test covers absolute path (passthrough), existing
    volume, and auto-created volume.

- [x] **T003** Normalize `Binds` + convert `Mounts` to resolved binds.
  - **What**: For each bind/volume mount, resolve the source and append a
    `src:dst[:ro]` entry to `cfg.Binds`.
  - **Why**: FR-002, FR-004, FR-005.
  - **Acceptance**: Created container has the resolved host path mounted.

## Phase 2 — Inspect

- [x] **T004** Report applied volume mounts in container inspect `Mounts`.
  - **Why**: FR-006.
  - **Acceptance**: `GET /containers/{id}/json` lists the volume with
    `Type: "volume"`, `Name`, `Source`, `Destination`.

## Phase 3 — Conformance + docs

- [x] **T005** Rewrite `containers.named_volume_mount_applied` to verify the
  mount is actually applied (live), not hard-coded fail.
  - **Acceptance**: Behavior observes `pass` live; `env` in mock.

- [x] **T006** Flip catalogue + baseline to `pass`; update COMPATIBILITY.md and
  ROADMAP.md.
  - **Acceptance**: `make conformance` (mock) gate OK; live report shows pass.
