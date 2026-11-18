// Package httpx holds small HTTP helpers.
package httpx

import (
	"net/http"
	"net/url"
	"strings"
)

// SameOriginGuard rejects a mutation whose Origin host differs from the request host.
// Requests with no Origin pass, because command-line clients send no Origin.
func SameOriginGuard(next http.Handler) http.Handler {
	return SameOriginGuardExempt(next, "", "")
}

// SameOriginGuardExempt is like SameOriginGuard but skips the origin check for requests
// that match the exact method and path.
func SameOriginGuardExempt(next http.Handler, method, path string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if method != "" && path != "" && r.Method == method && r.URL.Path == path {
			next.ServeHTTP(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !strings.EqualFold(u.Host, r.Host) {
				http.Error(w, "cross-origin request refused", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
