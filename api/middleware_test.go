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
	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/start", nil)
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
func TestPostWithNoOriginHeaderIsAllowed(t *testing.T) {
	s := NewServer(0)
	s.SetAllowedOrigins([]string{"http://localhost:8090"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/start", nil)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if rec.Code == http.StatusForbidden {
		t.Error("a request with no Origin header is same-origin or a CLI; it must not be rejected")
	}
}

func TestPostFromAllowedOriginIsNotRejected(t *testing.T) {
	s := NewServer(0)
	s.SetAllowedOrigins([]string{"http://localhost:8090"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/start", nil)
	req.Header.Set("Origin", "http://localhost:8090")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if rec.Code == http.StatusForbidden {
		t.Error("the allowed origin was rejected")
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
	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/start", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("got %d, want 403 — the safe default is to allow no cross-origin writes", rec.Code)
	}
}
