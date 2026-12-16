// Package api provides HTTP handlers for the vacuum agent harness
package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"github.com/morris/vacuum-agents/core"
)

// Server represents the API server
type Server struct {
	messageBus *core.MessageBus
	port       int
	startTime  time.Time
	isRunning  bool
}

// NewServer creates a new API server
func NewServer(port int) *Server {
	return &Server{
		port:      port,
		startTime: time.Now(),
	}
}

// SetMessageBus sets the message bus reference
func (s *Server) SetMessageBus(bus *core.MessageBus) {
	s.messageBus = bus
}

// Start starts the API server
func (s *Server) Start() error {
	router := mux.NewRouter()
	
	// Health and status
	router.HandleFunc("/api/v1/health", s.handleHealth).Methods("GET")
	router.HandleFunc("/api/v1/ping", s.handlePing).Methods("GET")
	router.HandleFunc("/api/v1/status", s.handleStatus).Methods("GET")
	
	// Basic info
	router.HandleFunc("/api/v1/info", s.handleInfo).Methods("GET")
	
	// API documentation
	router.HandleFunc("/api/v1", s.handleAPIDoc).Methods("GET")
	router.HandleFunc("/api/v1/", s.handleAPIDoc).Methods("GET")
	
	addr := fmt.Sprintf(":%d", s.port)
	
	s.isRunning = true
	
	log.Printf("API server starting on port %d", s.port)
	
	go func() {
		if err := http.ListenAndServe(addr, router); err != nil {
			log.Printf("API server error: %v", err)
			s.isRunning = false
		}
	}()
	
	return nil
}

// Stop stops the API server
func (s *Server) Stop() error {
	s.isRunning = false
	log.Println("API server stopped")
	return nil
}

// Handlers

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, map[string]interface{}{
		"status":    "healthy",
		"timestamp": time.Now().Format(time.RFC3339),
		"uptime":    time.Since(s.startTime).String(),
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
		"uptime":     time.Since(s.startTime).String(),
		"version":    "1.0.0",
		"isRunning": s.isRunning,
	}
	
	writeJSONResponse(w, http.StatusOK, status)
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, map[string]interface{}{
		"name":        "Vacuum Agent Harness",
		"version":     "1.0.0",
		"description": "AI-powered erotic gaming system with wet spot detection",
		"environment": getEnv("ENVIRONMENT", "development"),
		"startTime":   s.startTime.Format(time.RFC3339),
		"uptime":      time.Since(s.startTime).String(),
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

// RunServer runs a standalone API server (for testing)
func RunServer(port int) {
	server := NewServer(port)
	
	if err := server.Start(); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
	
	log.Printf("Server running on port %d", port)
	
	// Wait for interrupt
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan
	
	log.Println("Shutting down...")
	server.Stop()
}
