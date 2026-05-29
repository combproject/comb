package middleware

import (
	"net/http"

	"github.com/combproject/comb/pkg/version"
)

// APIVersion adds Docker-compatible version headers to every response.
func APIVersion(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "comb/"+version.Version)
		w.Header().Set("Api-Version", version.APIVersion)
		w.Header().Set("Docker-Experimental", "false")
		w.Header().Set("Ostype", "linux")
		next.ServeHTTP(w, r)
	})
}
