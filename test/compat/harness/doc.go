// Package harness provides the Docker Engine API conformance test harness for
// comb. It implements the two-tier strategy from
// specs/001-docker-api-conformance/research.md:
//
//   - Tier 1 (this package + test/compat): fast, deterministic, in-repo
//     per-endpoint contract tests that assert Docker wire compatibility. They
//     run with plain `go test` against an httptest server backed by a fake
//     runtime (mock mode), or against a live combd when COMB_TEST_SOCKET /
//     DOCKER_HOST is set (live mode).
//   - Tier 2 (test/conformance): a curated Moby integration subset run nightly
//     against a real combd (build tag `conformance`, non-gating initially).
//
// Behaviors that require a real container backend report Status "env" when no
// live daemon is configured; "env" is reported but never counts as a
// conformance failure (FR-012).
//
// Deviation from research R2: the reference client is implemented with the Go
// standard library net/http plus local wire-shape structs rather than the
// official github.com/docker/docker SDK. The only resolvable Docker SDK in the
// module graph is v24.0.0+incompatible (no go.sum for api/types), which would
// make the gate heavy and brittle. The local wire structs assert the same
// field names/shapes; swapping in github.com/docker/docker/api/types later is a
// drop-in replacement for the decode target.
package harness
