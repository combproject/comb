#!/usr/bin/env bash
# Run the Tier 1 Docker API conformance suite, emit a report, and enforce the
# regression gate against test/conformance/baseline.json.
#
# Usage: hack/conformance.sh [report-dir]
# Env:   COMB_TEST_SOCKET / DOCKER_HOST  -> run in live mode (otherwise mock)
#
# See specs/001-docker-api-conformance/quickstart.md
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

REPORT_DIR="${1:-$ROOT/.conformance}"
mkdir -p "$REPORT_DIR"

echo "==> Running Tier 1 conformance suite (report -> $REPORT_DIR)"
CONFORMANCE_REPORT_DIR="$REPORT_DIR" go test -count=1 ./test/compat/...

echo "==> Enforcing regression gate against baseline"
go run ./hack/conformancegate \
  -report "$REPORT_DIR/report.json" \
  -baseline "$ROOT/test/conformance/baseline.json"

echo "==> Report: $REPORT_DIR/report.md"
