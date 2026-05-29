package compat_test

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/combproject/comb/pkg/version"
	"github.com/combproject/comb/test/compat/harness"
)

// TestVersionNegotiation proves that the versioned and unversioned paths are
// equivalent and that the Api-Version header is advertised (FR-002,
// TS-US01-002, TS-EC-001).
func TestVersionNegotiation(t *testing.T) {
	d := harness.New(t)

	t.Run("versioned_equals_unversioned", func(t *testing.T) {
		b := harness.Check(rec, "version", "versioned == unversioned", "FR-002", "TS-US01-002")

		plain := readBody(t, d.Do(t, http.MethodGet, "/version", nil))
		versioned := readBody(t, d.Do(t, http.MethodGet, "/v1.41/version", nil))

		var a, c map[string]any
		_ = json.Unmarshal(plain, &a)
		_ = json.Unmarshal(versioned, &c)
		if a["ApiVersion"] != c["ApiVersion"] || a["Version"] != c["Version"] {
			b.Fail("versioned and unversioned /version differ")
			t.Errorf("version mismatch: plain=%v versioned=%v", a["ApiVersion"], c["ApiVersion"])
			return
		}
		b.Pass("/version and /v1.41/version resolve identically")
	})

	t.Run("api_version_header", func(t *testing.T) {
		b := harness.Check(rec, "version", "Api-Version header advertised", "FR-002")
		resp := d.Do(t, http.MethodGet, "/_ping", nil)
		defer resp.Body.Close()
		if got := resp.Header.Get("Api-Version"); got != version.APIVersion {
			b.Fail("Api-Version header = " + got)
			t.Errorf("Api-Version = %q, want %q", got, version.APIVersion)
			return
		}
		b.Pass("Api-Version advertised as " + version.APIVersion)
	})
}

func readBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return body
}
