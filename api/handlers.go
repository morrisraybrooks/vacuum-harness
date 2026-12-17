// Package api provides HTTP handlers for the vacuum agent harness
package api

import (
	"encoding/json"
	"fmt"
	"github.com/morris/vacuum-agents/config"
	"github.com/morris/vacuum-agents/hardware/adc"
	"net/http"
	"os"
	"sort"
	"time"
)

// Handlers

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, map[string]interface{}{
		"status":    "healthy",
		"timestamp": time.Now().Format(time.RFC3339),
		"uptime":    time.Since(s.started()).String(),
	})
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, map[string]interface{}{
		"message":   "pong",
		"timestamp": time.Now().Format(time.RFC3339),
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	status := map[string]interface{}{
		"timestamp": time.Now().Format(time.RFC3339),
		"uptime":    time.Since(s.started()).String(),
		"version":   "1.0.0",
		"isRunning": s.IsRunning(),
		"config":    s.configStatus(),
	}

	writeJSONResponse(w, http.StatusOK, status)
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, map[string]interface{}{
		"name":        "Vacuum Agent Harness",
		"version":     "1.0.0",
		"description": "AI-powered erotic gaming system with wet spot detection",
		"environment": getEnv("ENVIRONMENT", "development"),
		"startTime":   s.started().Format(time.RFC3339),
		"uptime":      time.Since(s.started()).String(),
	})
}

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	agents := []map[string]interface{}{}

	if orch := s.orchestratorRef(); orch != nil {
		for id, a := range orch.GetAgents() {
			agents = append(agents, map[string]interface{}{
				"id":          id,
				"name":        a.GetName(),
				"description": a.GetDescription(),
				"state":       fmt.Sprintf("%v", a.GetState()),
				"priority":    fmt.Sprintf("%v", a.GetPriority()),
			})
		}
	}

	sort.Slice(agents, func(i, j int) bool {
		return agents[i]["id"].(string) < agents[j]["id"].(string)
	})

	writeJSONResponse(w, http.StatusOK, map[string]interface{}{
		"count":     len(agents),
		"agents":    agents,
		"timestamp": time.Now().Format(time.RFC3339),
	})
}

func (s *Server) handleAPIDoc(w http.ResponseWriter, r *http.Request) {
	doc := map[string]interface{}{
		"name":        "Vacuum Agent Harness API",
		"version":     "1.0.0",
		"description": "REST API for AI-powered erotic gaming system",
		"endpoints": map[string]string{
			"GET /api/v1/health": "Health check",
			"GET /api/v1/ping":   "Ping endpoint",
			"GET /api/v1/status": "System status",
			"GET /api/v1/info":   "System information",
		},
	}

	writeJSONResponse(w, http.StatusOK, doc)
}

// Utility functions

func writeJSONResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(data)
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// configStatus is the config object in GET /api/v1/status: which file was
// loaded and every safety ceiling the floor refused.
func (s *Server) configStatus() map[string]any {
	path, clamps := s.configReport()
	return map[string]any{
		"path":    path,
		"clamped": clamps,
		"sensor":  s.sensorCapability(),
	}
}

// sensorCapability reports what the pressure front end can measure against
// what the config asks for.
func (s *Server) sensorCapability() config.SensorCapability {
	s.mu.RLock()
	c := s.harnessCfg
	s.mu.RUnlock()
	return c.Capability(adc.DefaultCalibration())
}
