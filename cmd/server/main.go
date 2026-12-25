// Package main provides the server entry point for the vacuum agent harness
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/morris/vacuum-agents/api"
	"github.com/morris/vacuum-agents/config"
	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/dialogue"
	"github.com/morris/vacuum-agents/fluid"
	"github.com/morris/vacuum-agents/game"
	"github.com/morris/vacuum-agents/monitoring"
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
	monitor      *monitoring.SystemMonitor
	// closeHardware releases the GPIO and SPI the guardian is wired to. It is
	// never nil: openMachine returns a no-op for dry-run.
	closeHardware func()

	// antiDetach watches the seal. Stopped before the hardware is released,
	// so its 100Hz loop is not still driving valves while the lines go back.
	antiDetach *safety.AntiDetachmentMonitor
	isRunning  bool
	startTime  time.Time
	port       int

	bindHost       string
	allowedOrigins []string

	configPath string

	loadedConfigPath string
	loadedConfig     config.Config
	loadedClamps     []config.Clamp

	// mem remembers sessions. Nil-safe: see recorder.
	mem *recorder
}

// SetRecorder gives the server its memory, to be handed to the API once it
// exists. A nil recorder records nothing and changes nothing else.
func (s *Server) SetRecorder(r *recorder) { s.mem = r }

// NewServer creates a new server
func NewServer(port int) *Server {
	return &Server{
		port:      port,
		startTime: time.Now(),
	}
}

// SetConfigPath sets the harness config file to load at boot.
func (s *Server) SetConfigPath(path string) { s.configPath = path }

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
	s.apiServer.SetConfig(s.loadedConfigPath, s.loadedConfig, s.loadedClamps)
	s.apiServer.SetMessageBus(s.messageBus)
	s.apiServer.SetOrchestrator(s.orchestrator)
	if s.mem.Available() {
		s.apiServer.SetRecorder(s.mem)
	}
	if s.monitor != nil {
		// A closure, so api does not import monitoring.
		m := s.monitor
		s.apiServer.SetSystemHealth(func() any { return m.GetHealth() })
	}
	// The seal watch is driven by the SESSION, not by the server: at rest the
	// AVL reads about atmosphere, which the monitor reads as a failing seal,
	// so starting it at boot would close the vent and run the pump on an
	// empty machine.
	if s.antiDetach != nil {
		s.apiServer.SetSealMonitor(s.antiDetach)
		log.Println("Anti-detachment monitor follows the session lifecycle")
	}
	log.Println("API server initialized")

	log.Println("Server initialized successfully")
	return nil
}

// initAgents initializes all agents
func (s *Server) initAgents() error {
	log.Println("Initializing agents...")

	// Load the config before the agents, so the guardian's ceilings come from
	// the file rather than from its compile-time defaults.
	path := s.configPath
	if path == "" {
		path = "config/harness.yaml"
	}
	harnessCfg, clamps, err := config.Load(path)
	if err != nil {
		// A present but unreadable file is fatal: that is a typo the operator
		// has to see, not something to paper over with defaults.
		return fmt.Errorf("loading config: %w", err)
	}
	for _, c := range clamps {
		log.Printf("ERROR: config %s: %s requested %.1f, clamped to %.1f by %s",
			path, c.Field, c.Requested, c.Applied, c.Limit)
	}
	for _, e := range harnessCfg.Validate() {
		log.Printf("ERROR: config %s: %v", path, e)
	}
	// The API server does not exist yet; Init creates it after initAgents.
	s.loadedConfigPath = path
	s.loadedConfig = harnessCfg
	s.loadedClamps = clamps

	guardian := safety.NewSafetyGuardianAgent()
	if err := guardian.ApplyConfig(harnessCfg); err != nil {
		return fmt.Errorf("applying config to the safety guardian: %w", err)
	}

	// Connect the guardian to the machine.
	//
	// Until now nothing in this codebase called SetHardwareCallbacks, so the
	// guardian ran blind (a nil pressure source makes its pressure check
	// return "no violation" without looking) and toothless (a nil stop
	// callback makes an emergency stop a log line that opens no valve).
	// Dry-run unless HARDWARE_LIVE says otherwise, and never live blind.
	reader, vent, hwMode, closeHW := openMachine()
	s.closeHardware = closeHW
	// One place holds the machine's current working level: the consequences
	// that change it relatively need somewhere to change it from, and the
	// guardian's ceiling check needs to know where it already is.
	level := newIntensityLevel()
	wireGuardian(guardian, reader, vent, level)
	log.Printf("Safety guardian wired to %s", hwMode)

	// The anti-detachment monitor: the reference implementation's "most
	// critical safety feature". Every constant it needs was ported and tested
	// long before any of the logic was, so the numbers were validated and
	// nothing read them.
	//
	// It is started by Start(), not here, and stopped before the hardware is
	// released. wireDetachment also subscribes it to bus emergency stops, so a
	// stop raised by any other agent stands it down; see wireDetachment for
	// why that path is load-bearing rather than tidy.
	// Handed to the API server in Init, once it exists: initAgents runs first,
	// so s.apiServer is still nil here.
	s.antiDetach = wireDetachment(reader, vent, s.messageBus)
	log.Printf("Anti-detachment monitor wired to %s", hwMode)

	// Create agents
	monitor := monitoring.NewSystemMonitor()

	// The consequence director is the agent that makes the machine do
	// something to a person, so it gets a named reference and its own wiring
	// rather than being built inline: every action it takes goes through the
	// guardian's veto. See wireConsequences.
	consequences := game.NewConsequenceDirector()

	// The game director gets a named reference too, so the consequence
	// director can consult the running game's settings. It never used to:
	// EnableConsequences read as off and the pump still ran, and the
	// IntensityMultiplier the presets set from 0.5 to 1.8 reached nothing at
	// all. See configScale.
	director := game.NewGameDirector()
	wireConsequencesWithGame(consequences, guardian, vent, level, gameConfigFrom(director.GetCurrentGameSnapshot))

	// Give the dialogue agent a voice. Nothing called SetTTSCallbacks before,
	// so it fell through to its simulated path: it slept for a length based
	// on the text and reported the line as spoken, which existed only as a
	// message on the bus.
	talker := dialogue.NewDialogueAgent()
	log.Printf("Dialogue voice: %s", wireVoice(talker))

	agents := []core.Agent{
		talker,
		fluid.NewFluidAnalyst(),
		director,
		game.NewArousalAnalyst(),
		motion.NewMotionJudgeAgent(),
		guardian,
		consequences,
		monitor,
	}

	// Say which agents were started blind. Three of them have no sensor
	// input in production and fail silent; see blindAgents.
	if blind := blindAgents(agents...); len(blind) > 0 {
		log.Printf("WARNING: %d agent(s) started with NO sensor input and will "+
			"report nothing forever: %s", len(blind), strings.Join(blind, ", "))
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

	// The monitor watches everyone but itself. Registration order does not
	// matter here: Watch only records ids, and an agent that has not answered
	// yet is reported unproven rather than healthy.
	for _, agent := range agents {
		if agent.GetID() != monitor.GetID() {
			monitor.Watch(agent.GetID())
		}
	}
	s.monitor = monitor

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

	// The seal monitor stops before the lines go back: it drives valves on its
	// own goroutine, and a 100Hz loop still running while the GPIO is released
	// would be writing to lines it no longer owns. Stopping it also reopens
	// the vent if a correction was standing.
	if s.antiDetach != nil {
		if err := s.antiDetach.Stop(); err != nil {
			log.Printf("Warning: Failed to stop the anti-detachment monitor: %v", err)
		}
	}

	// Release GPIO and SPI last, after every agent has stopped. ActuatorMachine
	// vents before it hands the lines back, so this is also the final vent.
	if s.closeHardware != nil {
		s.closeHardware()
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
	dbPath := flag.String("db", knowledgeDBPath(),
		"Knowledge database. Sessions and events are remembered here; empty disables persistence. "+
			"NOTE: SQLite needs cgo, so a binary cross-compiled with CGO_ENABLED=0 cannot persist.")
	cfgPath := flag.String("config", "config/harness.yaml",
		"Harness config file. Absent means defaults; present but unparseable is fatal.")
	origins := flag.String("allowed-origins", "",
		"Comma-separated browser origins allowed to change state, e.g. http://localhost:8090. "+
			"The server's own origin is always allowed. Empty permits no other page to POST.")
	flag.Parse()

	// The server's memory. Opened before the server so a failure is on the
	// screen before anything starts, and closed last so a shutdown still
	// writes. An unusable database is reported and then ignored: see
	// recorder.
	mem := openRecorder(*dbPath)
	defer mem.Close()

	// Create and initialize server
	server := NewServer(*port)
	server.SetRecorder(mem)
	server.SetBindHost(*bind)
	server.SetConfigPath(*cfgPath)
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

	// Ctrl-C and systemd's SIGTERM both cancel ctx, which unwinds runServer
	// through its deferred Stop.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := runServer(ctx, server); err != nil {
		log.Fatal(err)
	}
}

// lifecycle is the init/start/stop face of the server, narrow so a test can
// watch what actually ran.
type lifecycle interface {
	Init() error
	Start() error
	Stop() error
}

// runServer initializes and starts s, then runs it until ctx is done,
// stopping it on the way out.
//
// Stop is deferred as soon as Init succeeds and before Start is attempted:
// Init brings the agents up, so a failed Start still has something to take
// down. The old code reached log.Fatalf for both, and os.Exit skips
// deferred functions, so Stop never ran. A failed Init claimed nothing, so
// it returns without stopping -- calling Stop on a server that never
// initialized would be the opposite bug.
func runServer(ctx context.Context, s lifecycle) error {
	if err := s.Init(); err != nil {
		return fmt.Errorf("initialize server: %w", err)
	}
	defer func() {
		if err := s.Stop(); err != nil {
			log.Printf("Error stopping server: %v", err)
		}
	}()

	if err := s.Start(); err != nil {
		return fmt.Errorf("start server: %w", err)
	}

	<-ctx.Done()
	log.Println("Received interrupt signal, shutting down...")
	return nil
}

// sensorAgent is any agent that can say whether it has sensor input.
type sensorAgent interface {
	SensorsWired() bool
	GetName() string
}

// blindAgents names the agents that were started with no sensor input.
//
// The fluid analyst, the arousal analyst and the motion judge are all
// constructed, registered on the bus and started here with nothing wired:
// SetSensorCallbacks had no production caller at all, and
// SetMotionDataCallback had no caller anywhere, test or otherwise. Each
// fails SILENT rather than loudly — no fluid, no edges, no violations,
// forever — so a starved agent reads exactly like a quiet session and the
// server reported eight healthy agents.
//
// This does not invent a sensor. It stops the silence from passing for
// health, which is the same rule the guardian's missing temperature sensor
// and its hardware-fault source already follow.
//
// An agent with no sensors to wire is not blind; it is not a sensor agent,
// and listing it would turn this into noise.
func blindAgents(agents ...core.Agent) []string {
	var blind []string
	for _, a := range agents {
		s, ok := a.(sensorAgent)
		if !ok {
			continue
		}
		if !s.SensorsWired() {
			blind = append(blind, s.GetName())
		}
	}
	return blind
}
