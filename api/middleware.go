package api

import (
	"net/http"

	"github.com/gorilla/mux"
)

// isSafeMethod reports whether a method only reads. Safe methods are allowed
// from any origin so a dashboard page served from anywhere can poll state.
func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

// corsMiddleware allows reads from any origin and restricts state-changing
// requests to the configured origins.
//
// A request with no Origin header is same-origin or a non-browser client
// (curl, the kiosk page itself) and is allowed: Origin is set by browsers on
// cross-origin requests, which is exactly the case being guarded.
//
// The default list is empty, which refuses every cross-origin write. An
// operator who has not configured origins gets a machine no web page can
// drive.
func corsMiddleware(allowed []string) mux.MiddlewareFunc {
	permitted := make(map[string]bool, len(allowed))
	for _, o := range allowed {
		permitted[o] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")

			if origin != "" && permitted[origin] {
				// Echo the origin rather than "*": "*" cannot be combined
				// with credentials and says nothing about which origin won.
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
			} else if isSafeMethod(r.Method) {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

			if origin != "" && !permitted[origin] && !isSafeMethod(r.Method) {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
