package api

import (
	"net/http"
	"strings"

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

// sameOrigin reports whether the Origin header names this very server.
//
// Browsers send Origin on *every* request whose method is not GET or HEAD,
// same-origin included. Without this check the kiosk page could not press its
// own buttons: every POST from the UI would be rejected.
func sameOrigin(r *http.Request, origin string) bool {
	if origin == "" || r.Host == "" {
		return false
	}
	return origin == "http://"+r.Host || origin == "https://"+r.Host
}

// requiresJSONBody reports whether a method changes state and so must carry a
// JSON content type. A simple HTML form can only send form, plain or
// multipart content types, so demanding JSON means a cross-origin form POST
// cannot drive the machine even if the Origin check were somehow bypassed.
func requiresJSONBody(method string) bool {
	return !isSafeMethod(method)
}

// corsMiddleware restricts who may read and who may change state.
//
// Reads are allowed from the configured origins and from the server's own
// origin. State-changing requests additionally require a JSON content type.
//
// Access-Control-Allow-Origin is never "*": GET /api/v1/session returns the
// whole session -- game type, difficulty, targets, progress -- and a wildcard
// would let any page the user happens to visit read what is running right
// now.
//
// The default allowed list is empty. An operator who has not configured
// origins gets a machine that only its own pages and non-browser clients can
// reach.
func corsMiddleware(allowed []string) mux.MiddlewareFunc {
	permitted := make(map[string]bool, len(allowed))
	for _, o := range allowed {
		permitted[o] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			allowed := origin != "" && (permitted[origin] || sameOrigin(r, origin))

			// Vary on Origin unconditionally: the response differs by origin
			// whichever branch is taken, so a shared cache must not reuse it.
			w.Header().Set("Vary", "Origin")
			if allowed {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

			if origin != "" && !allowed && !isSafeMethod(r.Method) {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			if requiresJSONBody(r.Method) {
				ct := r.Header.Get("Content-Type")
				if i := strings.IndexByte(ct, ';'); i >= 0 {
					ct = ct[:i]
				}
				ct = strings.TrimSpace(strings.ToLower(ct))
				if ct != "" && ct != "application/json" {
					http.Error(w, "content type must be application/json", http.StatusUnsupportedMediaType)
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}
