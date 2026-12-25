package api

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"github.com/morris/vacuum-agents/config"
	"github.com/morris/vacuum-agents/core"
)

// defaultBindHost keeps the API on the loopback interface unless a deployment
// deliberately widens it. The harness drives hardware; binding every interface
// by default would put its control endpoints on the LAN.
const defaultBindHost = "127.0.0.1"

// Server serves the harness API.
type Server struct {
	mu sync.RWMutex
	// seal is the anti-detachment monitor, started and stopped with the
	// session. Nil when none is wired.
	seal SealMonitor

	messageBus   *core.MessageBus
	orchestrator *core.Orchestrator

	port     int
	bindHost string

	startTime time.Time
	isRunning bool

	allowedOrigins []string

	configPath   string
	harnessCfg   config.Config
	configClamps []config.Clamp

	listener net.Listener
	httpSrv  *http.Server

	hub *streamHub

	// recorder remembers sessions; nil means nothing is written.
	recorder SessionRecorder

	// systemHealth reports agent liveness, bus counters and host vitals.
	systemHealth func() any
}

// NewServer creates a new API server bound to the loopback interface.
// A port of 0 asks the kernel for a free port; read it back with Addr.
func NewServer(port int) *Server {
	return &Server{
		port:      port,
		bindHost:  defaultBindHost,
		startTime: time.Now(),
		hub:       newStreamHub(),
	}
}

// SetAllowedOrigins sets the origins permitted to make state-changing
// requests. The default is empty: no cross-origin writes at all.
func (s *Server) SetAllowedOrigins(origins []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.allowedOrigins = origins
}

// SetBindHost sets the interface to bind. Call it before Start.
func (s *Server) SetBindHost(host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bindHost = host
}

// SetMessageBus sets the message bus reference.
func (s *Server) SetMessageBus(bus *core.MessageBus) {
	s.mu.Lock()
	s.messageBus = bus
	if s.hub == nil {
		s.hub = newStreamHub()
	}
	s.mu.Unlock()

	// Tap the bus outside the lock: RegisterAgentHandler takes the bus lock,
	// and holding both is how deadlocks start.
	s.attachStream(bus)
}

// SetOrchestrator sets the orchestrator reference so the API can report agent
// state and reach agents.
// SealMonitor is the anti-detachment monitor's lifecycle, as the session
// drives it. Narrow on purpose: the API layer starts and stops the seal watch,
// it does not read or change its thresholds.
// SessionRecorder is the memory the server writes a session's life to.
//
// An INTERFACE, like SealMonitor above, so this package never takes on
// SQLite or cgo: the command that owns the database passes in something
// that satisfies it. Nothing here fails when it is absent — a build that
// cannot persist still runs the machine.
//
// Neither method returns an error: failing to write history must never fail
// the request that starts or ends a session on the hardware. The
// implementation logs its own trouble.
type SessionRecorder interface {
	SessionStarted(id string, meta map[string]interface{})
	SessionEnded(id string)
}

// RecorderStats is the optional half of a SessionRecorder: how much is
// stored. A recorder that cannot answer simply does not implement it, and
// the endpoint reports that it is recording without the counts.
type RecorderStats interface {
	Stats() (nodes, events int)
}

type SealMonitor interface {
	Start() error
	Stop() error
	Pause()
	Resume()
}

// SetSealMonitor attaches the anti-detachment monitor to the session
// lifecycle. Optional: with none attached the session behaves as before.
// SetSystemHealth gives the server a way to report system health.
//
// A func returning any, not a typed dependency, so this package does not
// import monitoring: the command that owns the monitor passes a closure
// over its GetHealth. Absent, the endpoint says nothing is watching.
func (s *Server) SetSystemHealth(f func() any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.systemHealth = f
}

func (s *Server) systemHealthOrNil() func() any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.systemHealth
}

// SetRecorder sets where sessions are remembered. Absent, nothing is
// recorded and everything else is unchanged.
func (s *Server) SetRecorder(r SessionRecorder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recorder = r
}

// recorderOrNil returns the recorder under the lock.
func (s *Server) recorderOrNil() SessionRecorder {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.recorder
}

func (s *Server) SetSealMonitor(m SealMonitor) {
	s.mu.Lock()
	s.seal = m
	s.mu.Unlock()
}

func (s *Server) sealMonitor() SealMonitor {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seal
}

func (s *Server) SetOrchestrator(o *core.Orchestrator) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orchestrator = o
}

// SetConfig stores the loaded config, the file it came from and the clamps
// the floor had to make. The clamps are served by GET /api/v1/status: a
// clamp nobody can see is the anti-goal this layer exists to prevent.
func (s *Server) SetConfig(path string, c config.Config, clamps []config.Clamp) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.configPath = path
	s.harnessCfg = c
	s.configClamps = clamps
}

// configReport returns the file path and the clamps, for handleStatus.
// The slice is never nil, so it serialises as [] and the settings page needs
// no nil check.
func (s *Server) configReport() (string, []config.Clamp) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	clamps := s.configClamps
	if clamps == nil {
		clamps = []config.Clamp{}
	}
	return s.configPath, clamps
}

// started returns the server's start time. Handlers must use this rather than
// reading s.startTime directly: the field is written under the lock.
func (s *Server) started() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.startTime
}

// orchestratorRef returns the orchestrator, or nil.
func (s *Server) orchestratorRef() *core.Orchestrator {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.orchestrator
}

// Addr returns the bound address. It is only meaningful after Start.
func (s *Server) Addr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

// IsRunning reports whether the server is serving.
func (s *Server) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isRunning
}

// Start binds the listener and serves in the background. It returns an error
// if the address cannot be bound, so a caller learns about a port clash here
// rather than from a log line later.
func (s *Server) Start() error {
	s.mu.Lock()
	if s.isRunning {
		s.mu.Unlock()
		return fmt.Errorf("api: already running")
	}
	addr := fmt.Sprintf("%s:%d", s.bindHost, s.port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("api: listen %s: %w", addr, err)
	}
	srv := &http.Server{
		Handler:           s.routesLocked(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.listener = ln
	s.httpSrv = srv
	s.isRunning = true
	s.mu.Unlock()

	log.Printf("API server listening on %s", ln.Addr().String())

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("API server: %v", err)
		}
		s.mu.Lock()
		s.isRunning = false
		s.mu.Unlock()
	}()

	return nil
}

// Stop shuts the server down gracefully, closing the listener so no further
// request can reach a handler. It is safe to call on a server that never
// started.
func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	srv := s.httpSrv
	s.httpSrv = nil
	s.listener = nil
	s.isRunning = false
	s.mu.Unlock()

	if srv == nil {
		return nil
	}
	if err := srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("api: shutdown: %w", err)
	}
	log.Println("API server stopped")
	return nil
}

// routes returns the API handler: the router wrapped in the origin policy.
//
// The middleware wraps the whole router rather than using router.Use, because
// gorilla/mux runs Use middleware only on *matched* routes. A POST to a path
// that does not exist would otherwise skip the origin check entirely, and a
// security control must not depend on which routes happen to be registered.
func (s *Server) routes() http.Handler {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.routesLocked()
}

// routesLocked returns the API handler. The caller must hold s.mu.
func (s *Server) routesLocked() http.Handler {
	return corsMiddleware(s.allowedOrigins)(s.routerLocked())
}

// routerForTest exposes the raw router so tests can walk the route table.
func (s *Server) routerForTest() *mux.Router {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.routerLocked()
}

// routerLocked builds the router. Every route in the API is registered here.
// The caller must hold s.mu.
func (s *Server) routerLocked() *mux.Router {
	router := mux.NewRouter()

	// Read endpoints. Paths and response shapes are unchanged.
	router.HandleFunc("/api/v1/health", s.handleHealth).Methods("GET")
	router.HandleFunc("/api/v1/ping", s.handlePing).Methods("GET")
	router.HandleFunc("/api/v1/status", s.handleStatus).Methods("GET")
	router.HandleFunc("/api/v1/info", s.handleInfo).Methods("GET")
	router.HandleFunc("/api/v1/agents", s.handleAgents).Methods("GET", "OPTIONS")
	// Session state.
	router.HandleFunc("/api/v1/session", s.handleSession).Methods("GET")
	router.HandleFunc("/api/v1/presets", s.handlePresets).Methods("GET")

	// The live view: a page, the feed it reads, and the one button that
	// stands in for hardware.
	router.HandleFunc("/live", s.handleLivePage).Methods("GET")
	router.HandleFunc("/api/v1/stream", s.handleStream).Methods("GET")
	router.HandleFunc("/api/v1/emit/edge", s.handleEmitEdge).Methods("POST", "OPTIONS")

	// Session control. None of these touches the e-stop.
	router.HandleFunc("/api/v1/knowledge", s.handleKnowledge).Methods("GET")
	router.HandleFunc("/api/v1/system", s.handleSystem).Methods("GET")
	router.HandleFunc("/api/v1/session/create", s.handleCreateSession).Methods("POST")
	router.HandleFunc("/api/v1/session/{id}/start", s.handleStartSession).Methods("POST")
	router.HandleFunc("/api/v1/session/{id}/pause", s.handlePauseSession).Methods("POST")
	router.HandleFunc("/api/v1/session/{id}/resume", s.handleResumeSession).Methods("POST")
	router.HandleFunc("/api/v1/session/{id}/end", s.handleEndSession).Methods("POST")

	router.HandleFunc("/api/v1", s.handleAPIDoc).Methods("GET")
	router.HandleFunc("/api/v1/", s.handleAPIDoc).Methods("GET")

	return router
}
