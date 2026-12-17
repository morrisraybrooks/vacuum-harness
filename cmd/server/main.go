// Package main provides the server entry point for the vacuum agent harness
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/morris/vacuum-agents/api"
	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/dialogue"
	"github.com/morris/vacuum-agents/fluid"
	"github.com/morris/vacuum-agents/game"
	"github.com/morris/vacuum-agents/motion"
	"github.com/morris/vacuum-agents/safety"
)

// =============================================================================
// Server
// =============================================================================

// Server represents the main server
type Server struct {
	messageBus   *core.MessageBus
	orchestrator *core.Orchestrator
	apiServer    *api.Server
	isRunning    bool
	startTime    time.Time
	port         int

	bindHost       string
	allowedOrigins []string
}

// NewServer creates a new server
func NewServer(port int) *Server {
	return &Server{
		port:      port,
		startTime: time.Now(),
	}
}

// SetBindHost sets the interface the API binds. Empty keeps the loopback
// default.
func (s *Server) SetBindHost(host string) { s.bindHost = host }

// SetAllowedOrigins sets the browser origins permitted to change state.
func (s *Server) SetAllowedOrigins(origins []string) { s.allowedOrigins = origins }

// =============================================================================
// Initialization
// =============================================================================

// Init initializes the server
func (s *Server) Init() error {
	log.Println("Initializing Vacuum Agent Harness Server...")

	// Initialize message bus
	s.messageBus = core.NewMessageBus(core.MessageBusConfig{
		BufferSize: 10000,
	})
	log.Println("Message bus initialized")

	// Initialize orchestrator
	s.orchestrator = core.NewOrchestrator(s.messageBus, core.OrchestratorConfig{
		StartTimeout:      30 * time.Second,
		StopTimeout:       30 * time.Second,
		StartOnInitialize: true,
	})
	log.Println("Orchestrator initialized")

	// Initialize agents
	if err := s.initAgents(); err != nil {
		return fmt.Errorf("failed to initialize agents: %v", err)
	}

	// Initialize API server
	s.apiServer = api.NewServer(s.port)
	if s.bindHost != "" {
		s.apiServer.SetBindHost(s.bindHost)
	}
	s.apiServer.SetAllowedOrigins(s.allowedOrigins)
	s.apiServer.SetMessageBus(s.messageBus)
	s.apiServer.SetOrchestrator(s.orchestrator)
	log.Println("API server initialized")

	log.Println("Server initialized successfully")
	return nil
}

// initAgents initializes all agents
func (s *Server) initAgents() error {
	log.Println("Initializing agents...")

	// Create agents
	agents := []core.Agent{
		dialogue.NewDialogueAgent(),
		fluid.NewFluidAnalyst(),
		game.NewGameDirector(),
		game.NewArousalAnalyst(),
		motion.NewMotionJudgeAgent(),
		safety.NewSafetyGuardianAgent(),
		game.NewConsequenceDirector(),
	}

	// Register agents with orchestrator
	for _, agent := range agents {
		if err := s.orchestrator.RegisterAgent(agent); err != nil {
			log.Printf("Warning: Failed to register agent %s: %v", agent.GetID(), err)
		}
	}

	// Initialize all agents
	for _, agent := range agents {
		if err := agent.Initialize(core.DefaultAgentConfig(agent.GetID(), agent.GetName(), agent.GetDescription())); err != nil {
			log.Printf("Warning: Failed to initialize agent %s: %v", agent.GetID(), err)
		}
	}

	log.Printf("Initialized %d agents", len(agents))
	return nil
}

// =============================================================================
// Lifecycle
// =============================================================================

// Start starts the server
func (s *Server) Start() error {
	if s.isRunning {
		return fmt.Errorf("server already running")
	}

	log.Println("Starting Vacuum Agent Harness Server...")

	// Start API server first so it's available even if agents take time.
	// A failed start is fatal: the API is how this harness is controlled, and
	// running the agents with no way to reach them is worse than not starting.
	if s.apiServer != nil {
		if err := s.apiServer.Start(); err != nil {
			return fmt.Errorf("start API server: %w", err)
		}
		log.Printf("API server started on %s", s.apiServer.Addr())
	}

	// Start agents
	if s.orchestrator != nil {
		if err := s.orchestrator.StartAll(); err != nil {
			log.Printf("Warning: Failed to start all agents: %v", err)
		}
	}

	s.isRunning = true
	log.Println("Server started successfully")

	// Log startup info
	s.logStartupInfo()

	return nil
}

// Stop stops the server
func (s *Server) Stop() error {
	log.Println("Stopping Vacuum Agent Harness Server...")

	// Stop the API server before the agents, so no in-flight request can
	// reach an agent that is shutting down.
	if s.apiServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.apiServer.Stop(ctx); err != nil {
			log.Printf("Warning: Failed to stop API server: %v", err)
		}
	}

	// Stop agents
	if s.orchestrator != nil {
		if err := s.orchestrator.StopAll(); err != nil {
			log.Printf("Warning: Failed to stop all agents: %v", err)
		}
	}

	s.isRunning = false
	log.Println("Server stopped")

	return nil
}

// logStartupInfo logs startup information
func (s *Server) logStartupInfo() {
	log.Println("")
	log.Println("========================================")
	log.Println("Vacuum Agent Harness Server")
	log.Println("========================================")
	log.Println("")
	log.Printf("Start time: %s\n", s.startTime.Format(time.RFC3339))
	log.Println("")

	if s.orchestrator != nil {
		agents := s.orchestrator.GetAgents()
		log.Printf("Agents: %d\n", len(agents))
		for id, agent := range agents {
			log.Printf("  - %s (%s)\n", id, agent.GetState())
		}
	}

	log.Println("")
	log.Printf("API Server running on port %d\n", s.port)
	log.Println("")
	log.Println("Available endpoints:")
	log.Println("  GET /api/v1/health - Health check")
	log.Println("  GET /api/v1/ping - Ping endpoint")
	log.Println("  GET /api/v1/status - System status")
	log.Println("  GET /api/v1/info - System information")
	log.Println("")
	log.Println("========================================")
}

// =============================================================================
// Main
// =============================================================================

func main() {
	// Parse command line flags
	port := flag.Int("port", 8080, "Port to listen on")
	debug := flag.Bool("debug", false, "Enable debug mode")
	bind := flag.String("bind", "127.0.0.1",
		"Interface to bind. The default keeps the control API off the LAN; widen it deliberately.")
	origins := flag.String("allowed-origins", "",
		"Comma-separated browser origins allowed to change state, e.g. http://localhost:8090. "+
			"The server's own origin is always allowed. Empty permits no other page to POST.")
	flag.Parse()

	// Create and initialize server
	server := NewServer(*port)
	server.SetBindHost(*bind)
	if *origins != "" {
		list := strings.Split(*origins, ",")
		for i := range list {
			list[i] = strings.TrimSpace(list[i])
		}
		server.SetAllowedOrigins(list)
	}

	if *debug {
		log.SetPrefix("[DEBUG] ")
		log.SetFlags(log.LstdFlags | log.Lshortfile)
	}

	// Initialize
	if err := server.Init(); err != nil {
		log.Fatalf("Failed to initialize server: %v", err)
	}

	// Start
	if err := server.Start(); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}

	// Wait for interrupt
	waitForInterrupt(server)
}

// waitForInterrupt waits for interrupt signal
func waitForInterrupt(server *Server) {
	// Channel for receiving signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Wait for signal
	<-sigChan

	log.Println("")
	log.Println("Received interrupt signal, shutting down...")

	// Stop server
	if err := server.Stop(); err != nil {
		log.Printf("Error stopping server: %v", err)
	}

	log.Println("Server stopped")
	os.Exit(0)
}
