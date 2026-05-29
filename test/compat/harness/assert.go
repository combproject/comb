package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// errorEnvelope is Docker's canonical error body shape: {"message": "..."}.
type errorEnvelope struct {
	Message string `json:"message"`
}

func encodeBody(body any) io.Reader {
	if body == nil {
		return nil
	}
	b, _ := json.Marshal(body)
	return bytes.NewReader(b)
}

// Behavior is a fluent helper to build and record a BehaviorResult against the
// catalogue's expected status.
type Behavior struct {
	rec       *Recorder
	id        string
	area      string
	operation string
	maps      []string
}

// Check starts a behavior assertion. area/operation must match a CatalogueEntry.
func Check(rec *Recorder, area, operation string, maps ...string) *Behavior {
	return &Behavior{rec: rec, id: behaviorID(area, operation), area: area, operation: operation, maps: maps}
}

func behaviorID(area, operation string) string {
	slug := strings.ToLower(operation)
	slug = strings.NewReplacer(
		" ", "_", "/", "_", "{", "", "}", "", "(", "", ")", "", "=", "eq", ".", "_",
	).Replace(slug)
	slug = strings.Trim(slug, "_")
	for strings.Contains(slug, "__") {
		slug = strings.ReplaceAll(slug, "__", "_")
	}
	return area + "." + slug
}

func (b *Behavior) expected() Status {
	if e, ok := catalogueIndex()[b.area+"|"+b.operation]; ok {
		return e.Expected
	}
	return StatusFail
}

// record finalizes the behavior with an observed status and detail.
func (b *Behavior) record(observed Status, detail string) {
	b.rec.Add(BehaviorResult{
		ID:        b.id,
		Area:      b.area,
		Operation: b.operation,
		Maps:      b.maps,
		Expected:  b.expected(),
		Observed:  observed,
		Detail:    detail,
	})
}

// Env marks the behavior as environment-skipped (e.g. no live daemon). It is
// reported but never gated (FR-012).
func (b *Behavior) Env(reason string) { b.record(StatusEnv, "env: "+reason) }

// Pass records a conformant behavior.
func (b *Behavior) Pass(detail string) { b.record(StatusPass, detail) }

// Partial records a partially-conformant behavior.
func (b *Behavior) Partial(detail string) { b.record(StatusPartial, detail) }

// Fail records a non-conformant behavior (this is an expected catalogue state
// for known gaps; it is NOT a Go test failure on its own).
func (b *Behavior) Fail(detail string) { b.record(StatusFail, detail) }

// ExpectStatus asserts the HTTP status code and records pass/fail accordingly.
func (b *Behavior) ExpectStatus(resp *http.Response, want int) bool {
	if resp.StatusCode == want {
		b.Pass(fmt.Sprintf("status %d", resp.StatusCode))
		return true
	}
	b.Fail(fmt.Sprintf("status %d, want %d", resp.StatusCode, want))
	return false
}

// ExpectErrorEnvelope asserts the status code AND a Docker-shaped
// {"message": ...} body, recording the result (FR-003).
func (b *Behavior) ExpectErrorEnvelope(resp *http.Response, wantStatus int) bool {
	if resp.StatusCode != wantStatus {
		b.Fail(fmt.Sprintf("status %d, want %d", resp.StatusCode, wantStatus))
		return false
	}
	body, _ := io.ReadAll(resp.Body)
	var env errorEnvelope
	if err := json.Unmarshal(body, &env); err != nil || env.Message == "" {
		b.Fail(fmt.Sprintf("malformed error envelope: %q", truncate(body)))
		return false
	}
	b.Pass(fmt.Sprintf("status %d, message=%q", wantStatus, truncate([]byte(env.Message))))
	return true
}

// DecodeJSONArray asserts the body is a JSON array (e.g. list endpoints) and
// returns the decoded slice for further inspection.
func (b *Behavior) DecodeJSONArray(resp *http.Response) ([]map[string]any, bool) {
	if resp.StatusCode != http.StatusOK {
		b.Fail(fmt.Sprintf("status %d, want 200", resp.StatusCode))
		return nil, false
	}
	var arr []map[string]any
	body, _ := io.ReadAll(resp.Body)
	if err := json.Unmarshal(body, &arr); err != nil {
		b.Fail(fmt.Sprintf("not a JSON array: %q", truncate(body)))
		return nil, false
	}
	b.Pass(fmt.Sprintf("200 JSON array (%d items)", len(arr)))
	return arr, true
}

// DecodeJSONObject asserts the body is a JSON object with all required fields
// present, recording pass/fail (a lightweight wire-shape check).
func (b *Behavior) DecodeJSONObject(resp *http.Response, requiredFields ...string) (map[string]any, bool) {
	if resp.StatusCode != http.StatusOK {
		b.Fail(fmt.Sprintf("status %d, want 200", resp.StatusCode))
		return nil, false
	}
	var obj map[string]any
	body, _ := io.ReadAll(resp.Body)
	if err := json.Unmarshal(body, &obj); err != nil {
		b.Fail(fmt.Sprintf("not a JSON object: %q", truncate(body)))
		return nil, false
	}
	var missing []string
	for _, f := range requiredFields {
		if _, ok := obj[f]; !ok {
			missing = append(missing, f)
		}
	}
	if len(missing) > 0 {
		b.Fail("missing fields: " + strings.Join(missing, ", "))
		return obj, false
	}
	b.Pass("fields present: " + strings.Join(requiredFields, ", "))
	return obj, true
}

func truncate(b []byte) string {
	s := string(b)
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}
