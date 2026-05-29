package compat_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/combproject/comb/test/compat/harness"
)

// TestImageConformance verifies image endpoints against the Docker contract
// (FR-001) and catalogues the known gaps (FR-008).
func TestImageConformance(t *testing.T) {
	d := harness.New(t)

	t.Run("list", func(t *testing.T) {
		b := harness.Check(rec, "images", "GET /images/json", "FR-001")
		resp := d.Do(t, http.MethodGet, "/images/json", nil)
		defer resp.Body.Close()
		if _, ok := b.DecodeJSONArray(resp); !ok {
			t.Errorf("GET /images/json did not return a JSON array (status %d)", resp.StatusCode)
		}
	})

	t.Run("pull", func(t *testing.T) {
		b := harness.Check(rec, "images", "POST /images/create (pull)", "FR-001")
		if !d.IsLive() {
			b.Env("requires a live daemon (containerd + network)")
			return
		}
		resp := d.Do(t, http.MethodPost, "/images/create?fromImage=busybox&tag=latest", nil)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			b.Fail(fmt.Sprintf("pull status %d, want 200", resp.StatusCode))
			t.Errorf("pull status = %d", resp.StatusCode)
			return
		}
		body, _ := io.ReadAll(resp.Body)
		s := string(body)
		if strings.Contains(s, `"error"`) || !strings.Contains(s, "Pull complete") {
			b.Fail("pull stream did not complete cleanly: " + s)
			t.Errorf("pull stream: %s", s)
			return
		}
		b.Pass("live pull completed (tag normalized, Pull complete frame)")
	})

	t.Run("search_catalogued_fail", func(t *testing.T) {
		b := harness.Check(rec, "images", "GET /images/search", "FR-008", "FR-009")
		resp := d.Do(t, http.MethodGet, "/images/search?term=busybox", nil)
		defer resp.Body.Close()
		arr, ok := b2decode(resp)
		if !ok {
			b.Fail("search returned malformed body")
			t.Error("search returned a non-array body")
			return
		}
		// Today search always returns []; that is a documented divergence, not a pass.
		b.Fail("search returns empty list regardless of term (roadmap Marco 2)")
		_ = arr
	})

	t.Run("distribution_inspect_catalogued_fail", func(t *testing.T) {
		b := harness.Check(rec, "images", "GET /distribution/{name}/json", "FR-008")
		resp := d.Do(t, http.MethodGet, "/distribution/busybox/json", nil)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			b.Fail("distribution inspect unexpected status")
			return
		}
		b.Fail("returns empty descriptor (roadmap Marco 2)")
	})

	t.Run("commit_catalogued_fail", func(t *testing.T) {
		b := harness.Check(rec, "images", "POST /commit", "FR-008")
		resp := d.Do(t, http.MethodPost, "/commit?container=anything", nil)
		defer resp.Body.Close()
		b.Fail("commit returns a fake digest (roadmap Marco 2)")
	})
}

// b2decode reads a JSON array body without recording (helper for search test).
func b2decode(resp *http.Response) ([]any, bool) {
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	var arr []any
	if err := jsonDecode(resp, &arr); err != nil {
		return nil, false
	}
	return arr, true
}
