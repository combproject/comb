package compat_test

import (
	"net/http"
	"testing"

	"github.com/combproject/comb/test/compat/harness"
)

// TestRuntimeOptionsFailLoudly ensures runtime options that are accepted by the
// API but not applied are catalogued as fail — never silently reported as a
// success (FR-008, FR-009, TS-US03-002, TS-EC-003).
func TestRuntimeOptionsFailLoudly(t *testing.T) {
	d := harness.New(t)

	cases := []struct {
		operation string
		body      map[string]any
		note      string
	}{
		{
			operation: "PortBindings applied",
			body: map[string]any{
				"Image":      "busybox",
				"HostConfig": map[string]any{"PortBindings": map[string]any{"80/tcp": []map[string]string{{"HostPort": "8080"}}}},
			},
			note: "port publishing parsed but not applied (roadmap Marco 1)",
		},
		{
			operation: "RestartPolicy applied",
			body: map[string]any{
				"Image":      "busybox",
				"HostConfig": map[string]any{"RestartPolicy": map[string]any{"Name": "always"}},
			},
			note: "restart policy parsed but not applied (roadmap Marco 1)",
		},
		{
			operation: "NetworkMode applied",
			body: map[string]any{
				"Image":      "busybox",
				"HostConfig": map[string]any{"NetworkMode": "mynet"},
			},
			note: "network mode parsed but not applied (roadmap Marco 1)",
		},
		{
			operation: "named volume mount applied",
			body: map[string]any{
				"Image":      "busybox",
				"HostConfig": map[string]any{"Mounts": []map[string]any{{"Type": "volume", "Source": "data", "Target": "/data"}}},
			},
			note: "named volume mounts not applied; only binds work (roadmap Marco 1)",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.operation, func(t *testing.T) {
			b := harness.Check(rec, "containers", tc.operation, "FR-008", "FR-009", "TS-EC-003")
			// The request must be accepted (parsed) without a malformed response,
			// but the option is known to have no real effect today → fail.
			resp := d.Do(t, http.MethodPost, "/containers/create?name=comb-opt-test", tc.body)
			resp.Body.Close()
			if resp.StatusCode >= 500 {
				t.Errorf("create with %s returned %d (malformed handling)", tc.operation, resp.StatusCode)
			}
			b.Fail(tc.note)
		})
	}
}
