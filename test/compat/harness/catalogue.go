package harness

import "github.com/combproject/comb/pkg/version"

// apiVersion is the Docker Engine API version comb targets.
const apiVersion = version.APIVersion

// Catalogue returns the expected conformance status for every behavior the
// suite covers, seeded from docs/COMPATIBILITY.md and
// contracts/docker-api-conformance.yaml (research.md R5).
//
// The IDs here MUST match the ids passed to Recorder.Add by the tests, so
// catalogue completeness can be asserted (see TestCatalogueCoversBehaviors).
func Catalogue() []CatalogueEntry {
	return []CatalogueEntry{
		// System
		{Area: "system", Operation: "GET /_ping", Expected: StatusPass},
		{Area: "system", Operation: "GET /version", Expected: StatusPass},
		{Area: "system", Operation: "GET /info", Expected: StatusPass},
		{Area: "system", Operation: "GET /events", Expected: StatusPass},
		{Area: "system", Operation: "GET /system/df", Expected: StatusPass, Note: "aggregates images/containers/volumes (Docker df shape)"},

		// Version negotiation
		{Area: "version", Operation: "versioned == unversioned", Expected: StatusPass},
		{Area: "version", Operation: "Api-Version header advertised", Expected: StatusPass},

		// Errors
		{Area: "errors", Operation: "404 not-found envelope", Expected: StatusPass},
		{Area: "errors", Operation: "501 not-implemented envelope", Expected: StatusPass},

		// Containers
		{Area: "containers", Operation: "GET /containers/json", Expected: StatusPass},
		{Area: "containers", Operation: "GET /containers/{id}/json (not found)", Expected: StatusPass},
		{Area: "containers", Operation: "lifecycle create/start/stop/rm", Expected: StatusPass, Note: "live mode"},
		{Area: "containers", Operation: "create by short image ref", Expected: StatusPass, Note: "ref normalized (feature 003); live mode"},
		{Area: "containers", Operation: "GET /containers/{id}/export", Expected: StatusPass, Note: "rootfs tar via temp mount (feature 005); live mode"},
		{Area: "containers", Operation: "POST /containers/{id}/attach", Expected: StatusPass, Note: "hijack stdin/stdout streaming via IO broker (feature 012); live mode"},
		{Area: "containers", Operation: "GET /containers/{id}/attach/ws", Expected: StatusPass, Note: "RFC 6455 WebSocket attach (feature 012)"},
		{Area: "containers", Operation: "GET /containers/{id}/logs", Expected: StatusPass, Note: "stdout/stderr captured by IO broker (feature 012); live mode"},

		// Runtime options (accepted but not applied)
		{Area: "containers", Operation: "PortBindings applied", Expected: StatusPass, Note: "iptables DNAT publishing (feature 006); live mode"},
		{Area: "containers", Operation: "RestartPolicy applied", Expected: StatusPass, Note: "supervisor restarts on exit (feature 007); live mode"},
		{Area: "containers", Operation: "RestartPolicy stop-suppresses", Expected: StatusPass, Note: "explicit stop disables policy (feature 007); live mode"},
		{Area: "containers", Operation: "NetworkMode applied", Expected: StatusPass, Note: "bridge attach + IP (feature 006); live mode"},
		{Area: "containers", Operation: "named volume mount applied", Expected: StatusPass, Note: "named volumes resolved + mounted (feature 002); live mode"},

		// Exec / attach
		{Area: "exec", Operation: "POST /exec/{id}/start hijack framing", Expected: StatusPass, Note: "TTY-aware framing (feature 012); live mode"},

		// Images
		{Area: "images", Operation: "GET /images/json", Expected: StatusPass},
		{Area: "images", Operation: "POST /images/create (pull)", Expected: StatusPass, Note: "ref normalized; live mode"},
		{Area: "images", Operation: "GET /images/search", Expected: StatusPass, Note: "Docker Hub search (feature 004); live mode"},
		{Area: "images", Operation: "GET /distribution/{name}/json", Expected: StatusPass, Note: "real descriptor via resolver (feature 004); live mode"},
		{Area: "images", Operation: "POST /commit", Expected: StatusPass, Note: "diff layer + manifest (feature 005); live mode"},

		// Build
		{Area: "build", Operation: "POST /build", Expected: StatusPass, Note: "BuildKit embedded; live mode"},
		{Area: "build", Operation: "POST /build/prune", Expected: StatusPass, Note: "BuildKit cache prune (feature 011)"},

		// Networks
		{Area: "networks", Operation: "GET /networks", Expected: StatusPass, Note: "real bridges (feature 008)"},
		{Area: "networks", Operation: "POST /networks/create", Expected: StatusPass, Note: "user-defined bridge (feature 008); live mode"},
		{Area: "networks", Operation: "POST /networks/{id}/connect", Expected: StatusPass, Note: "attach running container (feature 008); live mode"},
		{Area: "networks", Operation: "embedded DNS discovery", Expected: StatusPass, Note: "container name resolution on user nets (feature 009); live mode"},

		// Volumes
		{Area: "volumes", Operation: "GET /volumes", Expected: StatusPartial, Note: "in-memory"},

		// Compose (E2E)
		{Area: "compose", Operation: "up/down supported features", Expected: StatusPass, Note: "live mode"},
	}
}

// catalogueIndex maps behavior id -> expected status. The id convention is
// "<area>.<slug>"; tests use Expected(id) to fetch their expected status.
func catalogueIndex() map[string]CatalogueEntry {
	idx := map[string]CatalogueEntry{}
	for _, e := range Catalogue() {
		idx[e.Area+"|"+e.Operation] = e
	}
	return idx
}
