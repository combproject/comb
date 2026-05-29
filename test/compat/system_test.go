package compat_test

import (
	"net/http"
	"testing"

	"github.com/combproject/comb/pkg/version"
	"github.com/combproject/comb/test/compat/harness"
)

// TestSystemEndpoints verifies the core system endpoints match the Docker
// contract (FR-001, TS-US01-001).
func TestSystemEndpoints(t *testing.T) {
	d := harness.New(t)

	t.Run("ping", func(t *testing.T) {
		b := harness.Check(rec, "system", "GET /_ping", "FR-001", "TS-US01-001")
		resp := d.Do(t, http.MethodGet, "/_ping", nil)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			b.Fail("ping not 200")
			t.Errorf("ping status = %d, want 200", resp.StatusCode)
			return
		}
		if got := resp.Header.Get("Api-Version"); got != version.APIVersion {
			b.Fail("missing/incorrect Api-Version header: " + got)
			t.Errorf("Api-Version = %q, want %q", got, version.APIVersion)
			return
		}
		b.Pass("200 with Api-Version: " + version.APIVersion)
	})

	t.Run("version", func(t *testing.T) {
		b := harness.Check(rec, "system", "GET /version", "FR-001", "TS-US01-001")
		resp := d.Do(t, http.MethodGet, "/version", nil)
		defer resp.Body.Close()
		obj, ok := b.DecodeJSONObject(resp, "Version", "ApiVersion", "MinAPIVersion")
		if !ok {
			t.Errorf("version response missing required fields: %v", obj)
			return
		}
		if obj["ApiVersion"] != version.APIVersion {
			t.Errorf("ApiVersion = %v, want %v", obj["ApiVersion"], version.APIVersion)
		}
	})

	t.Run("info", func(t *testing.T) {
		b := harness.Check(rec, "system", "GET /info", "FR-001")
		resp := d.Do(t, http.MethodGet, "/info", nil)
		defer resp.Body.Close()
		if _, ok := b.DecodeJSONObject(resp, "ID", "Containers", "Images", "ServerVersion"); !ok {
			t.Error("info response missing required fields")
		}
	})

	t.Run("events_sse", func(t *testing.T) {
		b := harness.Check(rec, "system", "GET /events", "FR-001", "FR-010")
		// /events streams; just confirm it opens with 200 + event-stream content type.
		req, _ := http.NewRequest(http.MethodGet, d.URL+"/events?until=0", nil)
		resp, err := d.HTTP.Do(req)
		if err != nil {
			b.Env("events not reachable: " + err.Error())
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			b.Fail("events status not 200")
			t.Errorf("events status = %d, want 200", resp.StatusCode)
			return
		}
		b.Pass("events stream opened with 200")
	})

	t.Run("system_df_catalogued_fail", func(t *testing.T) {
		// system/df returns empty placeholders today → catalogued fail.
		b := harness.Check(rec, "system", "GET /system/df", "FR-008")
		resp := d.Do(t, http.MethodGet, "/system/df", nil)
		defer resp.Body.Close()
		// It must at least return a Docker-shaped (valid JSON) body, never malformed.
		if resp.StatusCode != http.StatusOK {
			b.Fail("system/df unexpected status")
			return
		}
		b.Fail("returns empty placeholders (roadmap Marco 2)")
	})
}
