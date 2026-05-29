# Quickstart: Docker API Conformance Suite

How to run, read, and extend the comb Docker API conformance suite. Built on the
project's actual stack (Go 1.26 · containerd · Docker Engine API v1.41).

## Prerequisites

- Go 1.26+ (`go version`)
- For **Tier 1 (mock mode)**: nothing else — runs with plain `go test`.
- For **Tier 1 (live mode)** and **Tier 2**: a running `combd` and (for real runtime
  behaviors) containerd on a Linux host with cgroup v2.

## Layout

```text
test/compat/         # Tier 1 — gating, deterministic contract tests
  harness/           # report model, daemon fixture, Docker-SDK assertions, catalogue
  *_test.go          # one file per Docker domain area
test/conformance/    # Tier 2 — Moby subset vs. real combd (nightly, -tags conformance)
  baseline.json      # accepted per-area status + quarantine list (regression gate input)
hack/conformance.sh  # run Tier 1, emit report, diff against baseline
```

## 1) Run the gating suite (Tier 1, mock mode)

```bash
# Fast, deterministic, no containerd required
go test ./test/compat/...

# Or via the project entrypoint (emits report.json + report.md, then diffs baseline)
./hack/conformance.sh
```

This spins the real `internal/api` server over `httptest` with a fake
`runtime.Runtime` (same pattern as `test/integration/api_test.go`) and asserts
Docker wire compatibility for every catalogued behavior.

## 2) Run against a live daemon (Tier 1, live mode)

```bash
# Start combd (separate terminal)
sudo combd --socket /run/comb/combd.sock

# Point the harness at it; backend-dependent checks now execute instead of skipping
export COMB_TEST_SOCKET=/run/comb/combd.sock      # or DOCKER_HOST=unix:///run/comb/combd.sock
go test ./test/compat/... -run Live
```

Behaviors that need a real runtime (actual container start, exec I/O, port effects)
run only in live mode. When no live daemon is configured they are reported with
status `env` and **excluded from the gate** (never counted as a failure — FR-012).

## 3) Run the upstream subset (Tier 2, nightly)

```bash
export DOCKER_HOST=unix:///run/comb/combd.sock
go test -tags conformance ./test/conformance/...
```

Tier 2 drives a curated subset of the Moby/Docker integration tests through the
official client. It is non-gating until an area stabilizes, then promoted.

## 4) Read the report

`./hack/conformance.sh` writes:

- `report.json` — machine-readable `ConformanceReport` (schema:
  `specs/001-docker-api-conformance/contracts/conformance-report.schema.yaml`).
- `report.md` — a per-area table of pass / partial / fail / env with diagnostics.

Example summary:

```text
AREA         PASS  PARTIAL  FAIL  ENV
system          4        0     1    0
containers     14        5     6    0    <- ports/restart/network/named-vol = fail (roadmap)
images          9        0     2    0
build           1        0     1    0
networks        0        4     2    0
volumes         0        4     1    0
GATE: OK (no regression vs baseline)
```

## 5) The regression gate

`hack/conformance.sh` compares the run to `test/conformance/baseline.json`:

- An area that was `pass` and is now `partial`/`fail` → **gate fails** (FR-006).
- Known gaps catalogued as `fail`/`partial` stay green (no false alarms).
- An improvement (`fail`→`pass`) is allowed and prompts a reviewed baseline update
  so the win is locked in.

## 6) Add a new conformance check

1. Add/adjust the `CatalogueEntry` (expected status) in `test/compat/harness/catalogue.go`.
2. Write the assertion in the matching `test/compat/<area>_test.go`, decoding
   responses with the official Docker SDK types and asserting status + envelope.
3. Tag it with the FR/NFR + `TS-*` id in `BehaviorResult.Maps` (traceability gate).
4. Run `./hack/conformance.sh`; if it's a genuine improvement, update `baseline.json`.
5. Reconcile `docs/COMPATIBILITY.md` so docs match measured results (FR-007).

## Quality checks (project-wide)

```bash
gofmt -l .            # must be empty
go vet ./...
golangci-lint run ./...
go build ./...
go test ./...         # includes Tier 1 mock-mode conformance
```

## Troubleshooting

- **Everything reports `env`**: no live daemon — set `COMB_TEST_SOCKET`/`DOCKER_HOST`, or expect mock-mode coverage only.
- **SDK decode error on a PASS endpoint**: response drifted from the Docker shape — that's a real conformance failure; fix the handler, don't loosen the test.
- **Gate fails after an intended improvement**: update `test/conformance/baseline.json` in the same PR (reviewed).
- **Flaky Tier 2 case**: quarantine within 24h per the policy in `research.md` (R6); critical-path lifecycle flakes may not be quarantined.
