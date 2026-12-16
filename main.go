// Package main is the entry point for the vacuum agent system
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/knowledge"
)

// =============================================================================
// Configuration
// =============================================================================

// Config holds the application configuration
type Config struct {
	DatabasePath    string        // Path to SQLite database
	HTTPPort        int           // HTTP server port
	MessageBus      core.MessageBusConfig
	Orchestrator    core.OrchestratorConfig
	LogLevel        string        // debug, info, warning, error
	Environment     string        // development, production
}

// LoadConfig loads configuration from environment
func LoadConfig() Config {
	config := Config{
		DatabasePath: filepath.Join(os.Getenv("HOME"), ".vacuum", "agents.db"),
		HTTPPort:     8080,
		MessageBus:   core.DefaultMessageBusConfig(),
		Orchestrator: core.DefaultOrchestratorConfig(),
		LogLevel:     "info",
		Environment:  "development",
	}
	
	// Override from environment
	if port := os.Getenv("PORT"); port != "" {
		fmt.Sscanf(port, "%d", &config.HTTPPort)
	}
	
	if dbPath := os.Getenv("DATABASE_PATH"); dbPath != "" {
		config.DatabasePath = dbPath
	}
	
	if logLevel := os.Getenv("LOG_LEVEL"); logLevel != "" {
		config.LogLevel = logLevel
	}
	
	return config
}

// =============================================================================
// Application
// =============================================================================

// Application is the main application structure
type Application struct {
	config       Config
	messageBus   *core.MessageBus
	knowledgeGraph *knowledge.KnowledgeGraph
	orchestrator *core.Orchestrator
	httpServer   *http.Server
	startedAt    time.Time
}

// NewApplication creates a new application instance
func NewApplication(config Config) (*Application, error) {
	app := &Application{
		config: config,
	}
	
	// Initialize message bus
	app.messageBus = core.NewMessageBus(config.MessageBus)
	
	// Initialize knowledge graph
	kg, err := knowledge.NewKnowledgeGraph(knowledge.DefaultKnowledgeGraphConfig(config.DatabasePath))
	if err != nil {
		return nil, fmt.Errorf("failed to create knowledge graph: %w", err)
	}
	app.knowledgeGraph = kg
	
	// Initialize orchestrator
	app.orchestrator = core.NewOrchestrator(app.messageBus, config.Orchestrator)
	
	return app, nil
}

// =============================================================================
// Agent Registration
// =============================================================================

// registerAgents registers all agents with the orchestrator
func (app *Application) registerAgents() error {
	// Register agent factories
	// These would be imported from their respective packages
	
	// For now, we'll demonstrate with a simple agent
	app.orchestrator.RegisterFactory("system_monitor", func() core.Agent {
		agent := core.NewBaseAgent("system_monitor", "System Monitor", "Monitors system health")
		agent.SetConfig(core.DefaultAgentConfig("system_monitor", "System Monitor", "Monitors system health"))
		return agent
	})
	
	// In a complete implementation, we would register all agents:
	// - GameDirectorAgent
	// - ArousalAnalystAgent
	// - ConsequenceDirectorAgent
	// - SafetyGuardianAgent
	// - MotionJudgeAgent
	// - DialogueAgent
	// - FluidAnalystAgent
	// - SystemMonitorAgent
	
	return nil
}

// =============================================================================
// HTTP API
// =============================================================================

// setupHTTP sets up the HTTP server
func (app *Application) setupHTTP() error {
	mux := http.NewServeMux()
	
	// Health check endpoint
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"status":"ok","timestamp":"%s"}`, time.Now().Format(time.RFC3339))
	})
	
	// Agents status endpoint
	mux.HandleFunc("GET /api/agents", func(w http.ResponseWriter, r *http.Request) {
		status := app.orchestrator.GetStatus()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, "%+v", status)
	})
	
	// Message bus stats
	mux.HandleFunc("GET /api/messagebus", func(w http.ResponseWriter, r *http.Request) {
		stats := app.messageBus.GetStats()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, "%+v", stats)
	})
	
	// Start all agents
	mux.HandleFunc("POST /api/agents/start", func(w http.ResponseWriter, r *http.Request) {
		if err := app.orchestrator.StartAll(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "All agents started")
	})
	
	// Stop all agents
	mux.HandleFunc("POST /api/agents/stop", func(w http.ResponseWriter, r *http.Request) {
		if err := app.orchestrator.StopAll(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "All agents stopped")
	})
	
	// Knowledge graph stats
	mux.HandleFunc("GET /api/knowledge", func(w http.ResponseWriter, r *http.Request) {
		stats := app.knowledgeGraph.GetStats()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, "%+v", stats)
	})
	
	app.httpServer = &http.Server{
		Addr:    fmt.Sprintf(":%d", app.config.HTTPPort),
		Handler: mux,
	}
	
	return nil
}

// =============================================================================
// Lifecycle
// =============================================================================

// Start starts the application
func (app *Application) Start() error {
	log.Printf("Starting Vacuum Agent System...")
	
	// Register agents
	if err := app.registerAgents(); err != nil {
		return fmt.Errorf("failed to register agents: %w", err)
	}
	
	// Initialize orchestrator
	if err := app.orchestrator.Initialize(nil); err != nil {
		return fmt.Errorf("failed to initialize orchestrator: %w", err)
	}
	
	// Setup HTTP server
	if err := app.setupHTTP(); err != nil {
		return fmt.Errorf("failed to setup HTTP server: %w", err)
	}
	
	// Start HTTP server
	go func() {
		log.Printf("HTTP server listening on port %d", app.config.HTTPPort)
		if err := app.httpServer.ListenAndServe(); err != http.ErrServerClosed {
			log.Printf("HTTP server error: %v", err)
		}
	}()
	
	// Start agents
	if app.config.Orchestrator.StartOnInitialize {
		if err := app.orchestrator.StartAll(); err != nil {
			log.Printf("Warning: failed to start some agents: %v", err)
		}
	}
	
	app.startedAt = time.Now()
	log.Printf("Vacuum Agent System started successfully")
	
	return nil
}

// Stop stops the application
func (app *Application) Stop() error {
	log.Printf("Stopping Vacuum Agent System...")
	
	// Stop HTTP server
	if app.httpServer != nil {
		if err := app.httpServer.Shutdown(nil); err != nil {
			log.Printf("Warning: HTTP server shutdown error: %v", err)
		}
	}
	
	// Stop agents
	if err := app.orchestrator.StopAll(); err != nil {
		log.Printf("Warning: failed to stop some agents: %v", err)
	}
	
	// Stop message bus
	app.messageBus.Stop()
	
	// Close knowledge graph
	if err := app.knowledgeGraph.Close(); err != nil {
		log.Printf("Warning: failed to close knowledge graph: %v", err)
	}
	
	log.Printf("Vacuum Agent System stopped")
	return nil
}

// =============================================================================
// Main
// =============================================================================

func main() {
	// Load configuration
	config := LoadConfig()
	
	// Create application
	app, err := NewApplication(config)
	if err != nil {
		log.Fatalf("Failed to create application: %v", err)
	}
	
	// Start application
	if err := app.Start(); err != nil {
		log.Fatalf("Failed to start application: %v", err)
	}
	
	// Handle signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	
	// Wait for signal
	<-sigChan
	
	// Stop application
	if err := app.Stop(); err != nil {
		log.Printf("Error stopping application: %v", err)
	}
}
