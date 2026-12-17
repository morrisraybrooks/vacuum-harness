package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestPostFromDisallowedOriginIsRejected: CORS was Access-Control-Allow-Origin
// "*". With POST control endpoints that lets any page the user visits drive
// the machine.
func TestPostFromDisallowedOriginIsRejected(t *testing.T) {
	s := NewServer(0)
	s.SetAllowedOrigins([]string{"http://localhost:8090"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/create", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("got %d, want 403 — a page on the LAN must not drive the machine", rec.Code)
	}
}

func TestGetFromAnyOriginIsAllowed(t *testing.T) {
	s := NewServer(0)
	s.SetAllowedOrigins([]string{"http://localhost:8090"})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("got %d, want 200", rec.Code)
	}
}

// TestPostWithNoOriginHeaderIsAllowed: curl and a kiosk browser on the same
// origin both send no Origin header.
// TestPostWithNoOriginHeaderReachesTheHandler must target a registered route,
// or a 404 from an unmatched path would satisfy "not 403" without any handler
// running and the security claim would go untested.
func TestPostWithNoOriginHeaderReachesTheHandler(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	s.SetAllowedOrigins([]string{"http://localhost:8090"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/create", nil)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if rec.Code == http.StatusForbidden {
		t.Error("a non-browser client sends no Origin; it must not be rejected")
	}
	// 400 proves decodeBody ran: the request reached the handler.
	if rec.Code != http.StatusBadRequest {
		t.Errorf("got %d, want 400 from the empty body — the handler was not reached", rec.Code)
	}
}

func TestPostFromAllowedOriginIsNotRejected(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	s.SetAllowedOrigins([]string{"http://localhost:8090"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/create", nil)
	req.Header.Set("Origin", "http://localhost:8090")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if rec.Code == http.StatusForbidden {
		t.Error("the allowed origin was rejected")
	}
	if rec.Code != http.StatusBadRequest {
		t.Errorf("got %d, want 400 from the empty body — the handler was not reached", rec.Code)
	}
}

// TestAllowOriginIsEchoedNotWildcard: "*" cannot be combined with credentials
// and tells a browser nothing about which origin was permitted.
func TestAllowOriginIsEchoedNotWildcard(t *testing.T) {
	s := NewServer(0)
	s.SetAllowedOrigins([]string{"http://localhost:8090"})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Header.Set("Origin", "http://localhost:8090")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:8090" {
		t.Errorf("Allow-Origin = %q, want the echoed origin", got)
	}
}

// TestNoAllowedOriginsRejectsCrossOriginPost: an operator who never configured
// origins must not get a machine that any page can drive.
func TestNoAllowedOriginsRejectsCrossOriginPost(t *testing.T) {
	s := NewServer(0) // SetAllowedOrigins never called
	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/create", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("got %d, want 403 — the safe default is to allow no cross-origin writes", rec.Code)
	}
}
