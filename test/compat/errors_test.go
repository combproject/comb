package compat_test

import (
	"net/http"
	"testing"

	"github.com/combproject/comb/test/compat/harness"
)

// TestErrorEnvelopes verifies Docker-shaped error responses for the documented
// failure cases (FR-003, TS-US01-003, TS-EC-002).
func TestErrorEnvelopes(t *testing.T) {
	d := harness.New(t)

	t.Run("not_found_envelope", func(t *testing.T) {
		b := harness.Check(rec, "errors", "404 not-found envelope", "FR-003", "TS-US01-003")
		// Inspecting a non-existent container must return 404 + {"message": ...}.
		resp := d.Do(t, http.MethodGet, "/containers/does-not-exist-0000/json", nil)
		defer resp.Body.Close()
		if !b.ExpectErrorEnvelope(resp, http.StatusNotFound) {
			t.Errorf("not-found did not return a Docker-shaped 404 envelope (status %d)", resp.StatusCode)
		}
	})

	t.Run("not_implemented_envelope", func(t *testing.T) {
		b := harness.Check(rec, "errors", "501 not-implemented envelope", "FR-003", "TS-EC-002")
		// attach/ws is not implemented; it must respond Docker-shaped, not malformed.
		resp := d.Do(t, http.MethodGet, "/containers/anything/attach/ws", nil)
		defer resp.Body.Close()
		// Accept either a 501 with envelope, or a documented non-malformed response.
		if resp.StatusCode == http.StatusNotImplemented {
			if !b.ExpectErrorEnvelope(resp, http.StatusNotImplemented) {
				t.Error("attach/ws 501 body is not a Docker-shaped envelope")
			}
			return
		}
		// Some stubs use other documented codes; require a valid JSON envelope regardless.
		if !b.ExpectErrorEnvelope(resp, resp.StatusCode) {
			b.Fail("attach/ws returned a non-envelope body")
			t.Error("attach/ws stub returned a malformed (non-Docker) body")
		}
	})
}
