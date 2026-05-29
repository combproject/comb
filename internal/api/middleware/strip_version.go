package middleware

import (
	"net/http"
	"regexp"
)

var versionPrefix = regexp.MustCompile(`^/v\d+\.\d+/`)

// StripVersionPrefix removes the Docker API version prefix from the URL path.
// e.g. /v1.41/containers/json → /containers/json
func StripVersionPrefix(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if versionPrefix.MatchString(r.URL.Path) {
			r.URL.Path = "/" + versionPrefix.ReplaceAllString(r.URL.Path, "")
			if r.URL.RawPath != "" {
				r.URL.RawPath = "/" + versionPrefix.ReplaceAllString(r.URL.RawPath, "")
			}
		}
		next.ServeHTTP(w, r)
	})
}
