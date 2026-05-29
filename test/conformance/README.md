# Tier 2 Conformance (upstream subset)

This directory holds the **Tier 2** conformance suite: a curated subset of the
Moby/Docker integration tests plus a `docker compose` smoke test, run against a
**live** `combd`. It is gated behind the `conformance` build tag and is
**non-gating** in per-PR CI until an area is promoted (see
`specs/001-docker-api-conformance/research.md` R1).

## Run

```bash
export DOCKER_HOST=unix:///run/comb/combd.sock   # or COMB_TEST_SOCKET=/path/to.sock
go test -tags conformance ./test/conformance/...
# or
make conformance-upstream
```

If no live daemon is configured, the tests skip (they never report a false
failure — FR-012).

## Scope (initial subset)

- `container` — create/start/stop/rm, inspect, logs
- `image` — pull/list/inspect/tag/rm
- `system` — `_ping`, `version`, `info`, `events`
- `compose` — multi-service up/down using only supported runtime features

The authoritative gating signal remains the deterministic **Tier 1** suite in
`test/compat/`.

## Regression baseline & gate

`baseline.json` records the accepted per-behavior status used by the gate
(`hack/conformancegate`). A behavior whose baseline is `pass` that is observed
`partial`/`fail` fails the gate; known gaps catalogued as `fail`/`partial` stay
green; `env` results are ignored.

When a behavior improves (`fail`/`partial` → `pass`), the gate prints an
`IMPROVEMENT` line — update `baseline.json` in the same PR (reviewed) to lock
the win in.

## Flaky-case quarantine policy (FR-011, research.md R6)

- A flaky Tier 2 case is added to the `quarantine` array in `baseline.json`
  **within 24h**, with an owner and a tracking note in the PR. Quarantined
  behaviors are still reported but excluded from the gate.
- **Critical-path lifecycle behaviors may NOT be quarantined** (create/start/
  stop/rm, ping, version). If one is flaky, it blocks merge until fixed.
- Quarantine is temporary: each entry must have a tracking issue and be revisited
  before the next release.
