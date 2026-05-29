package middleware

import "net/http"

// Auth is a placeholder for future token-based auth.
func Auth(next http.Handler) http.Handler {
	return next
}
