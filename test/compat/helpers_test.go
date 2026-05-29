package compat_test

import (
	"encoding/json"
	"io"
	"net/http"
)

// jsonDecode decodes an HTTP response body into v.
func jsonDecode(resp *http.Response, v any) error {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}
