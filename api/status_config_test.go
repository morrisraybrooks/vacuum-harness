package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/morris/vacuum-agents/config"
	"github.com/morris/vacuum-agents/safety/limits"
)

type statusConfigBody struct {
	Config struct {
		Path    string `json:"path"`
		Clamped []struct {
			Field     string  `json:"field"`
			Requested float64 `json:"requested"`
			Applied   float64 `json:"applied"`
			Limit     string  `json:"limit"`
		} `json:"clamped"`
	} `json:"config"`
}

func statusConfig(t *testing.T, s *Server) statusConfigBody {
	t.Helper()
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/status", nil))
	var body statusConfigBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("status is not the shape the settings page reads: %v", err)
	}
	return body
}

func TestStatusReportsEveryClamp(t *testing.T) {
	s := NewServer(0)
	c := config.Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 400.0
	clamps := c.ClampToFloor()
	s.SetConfig("config/harness.yaml", c, clamps)

	body := statusConfig(t, s)
	if len(body.Config.Clamped) < 1 {
		t.Fatalf("got %d clamps in status, want 1 — a silent clamp is the anti-goal", len(body.Config.Clamped))
	}
	if body.Config.Clamped[0].Requested != 400.0 {
		t.Errorf("status does not say what was asked for: %+v", body.Config.Clamped[0])
	}
	if body.Config.Clamped[0].Applied != limits.MaxPressureStimulationMmHg {
		t.Errorf("status does not say what was applied: %+v", body.Config.Clamped[0])
	}
	if body.Config.Path != "config/harness.yaml" {
		t.Errorf("status does not say which file: %q", body.Config.Path)
	}
}

// An empty clamp list must serialise as [] and not null, so the page can
// render it without a nil check.
func TestNoClampsSerialisesAsAnEmptyArray(t *testing.T) {
	s := NewServer(0)
	s.SetConfig("config/harness.yaml", config.Default(), nil)

	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/status", nil))
	if got := rec.Body.String(); !contains(got, `"clamped":[]`) {
		t.Errorf("clamped is not an empty array in: %s", got)
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (func() bool {
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	})()
}
