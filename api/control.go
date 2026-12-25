package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/gorilla/mux"

	"github.com/morris/vacuum-agents/game"
	"github.com/morris/vacuum-agents/safety"
)

// Agent IDs as registered in cmd/server/main.go.
const (
	gameDirectorID   = "game_director"
	safetyGuardianID = "safety_guardian"
)

// errNoOrchestrator means the API has no orchestrator wired, so no agent can
// be reached. Callers map it to 503.
var errNoOrchestrator = errors.New("orchestrator not available")

// gameDirector returns the running GameDirector.
func (s *Server) gameDirector() (*game.GameDirector, error) {
	s.mu.RLock()
	orch := s.orchestrator
	s.mu.RUnlock()

	if orch == nil {
		return nil, errNoOrchestrator
	}
	agent, ok := orch.GetAgent(gameDirectorID)
	if !ok {
		return nil, fmt.Errorf("%w: agent %q is not registered", errNoOrchestrator, gameDirectorID)
	}
	gd, ok := agent.(*game.GameDirector)
	if !ok {
		return nil, fmt.Errorf("%w: agent %q is %T, not *game.GameDirector", errNoOrchestrator, gameDirectorID, agent)
	}
	return gd, nil
}

// writeAgentError maps a gameDirector() failure onto a response.
func writeAgentError(w http.ResponseWriter, err error) {
	if errors.Is(err, errNoOrchestrator) {
		writeJSONResponse(w, http.StatusServiceUnavailable, map[string]any{"error": err.Error()})
		return
	}
	writeJSONResponse(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
}

// handleSession reports the current session.
//
// With no session running it returns 200 with {"active": false} rather than a
// 404: a UI polling for state should not have to treat "nothing running" as an
// error.
func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	gd, err := s.gameDirector()
	if err != nil {
		writeAgentError(w, err)
		return
	}

	// Snapshot, never the live pointer: GetCurrentGame returns the struct the
	// engine is still mutating, and encoding it here races every transition.
	session, ok := gd.GetCurrentGameSnapshot()
	if !ok {
		writeJSONResponse(w, http.StatusOK, map[string]any{"active": false})
		return
	}
	writeJSONResponse(w, http.StatusOK, map[string]any{"active": true, "session": session})
}

// createSessionRequest is the body of POST /api/v1/session/create.
type createSessionRequest struct {
	// Preset names a built-in game. When set, the other fields are ignored.
	Preset      string  `json:"preset"`
	GameType    string  `json:"gameType"`
	GameMode    string  `json:"gameMode"`
	GameName    string  `json:"gameName"`
	Difficulty  string  `json:"gameDifficulty"`
	DurationMs  int64   `json:"durationMs"`
	TargetEdges int     `json:"targetEdges"`
	TargetScore float64 `json:"targetScore"`
}

// decodeBody reads a JSON body, treating an absent or empty body as a 400
// rather than letting a zero-valued struct through.
func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Body == nil {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"error": "request body required"})
		return false
	}
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		msg := "malformed JSON body"
		if errors.Is(err, io.EOF) {
			msg = "request body required"
		}
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"error": msg})
		return false
	}
	return true
}

// sessionFor resolves the session named in the URL, writing 404 if it is not
// found. Every transition checks this first so an unknown id can never reach
// GameDirector.
func (s *Server) sessionFor(w http.ResponseWriter, r *http.Request) (*game.GameDirector, string, bool) {
	gd, err := s.gameDirector()
	if err != nil {
		writeAgentError(w, err)
		return nil, "", false
	}
	id := mux.Vars(r)["id"]
	// Only active sessions can be transitioned. GetGame also searches ended
	// sessions, which would turn "this session is over" into a 409 carrying a
	// not-found message from the engine.
	if !gd.IsSessionActive(id) {
		writeJSONResponse(w, http.StatusNotFound, map[string]any{"error": "no such active session: " + id})
		return nil, "", false
	}
	return gd, id, true
}

// writeTransitionResult maps a GameDirector transition error onto a response.
// A refused transition is 409: the request was well formed and the session
// exists, but the session is not in a state that allows it.
func writeTransitionResult(w http.ResponseWriter, gd *game.GameDirector, id string, err error) {
	if err != nil {
		// A session that vanished between the active check and here is gone,
		// not in conflict. Everything else is a refused transition.
		status := http.StatusConflict
		if strings.Contains(err.Error(), "not found") {
			status = http.StatusNotFound
		}
		writeJSONResponse(w, status, map[string]any{"error": err.Error()})
		return
	}
	session, _ := gd.GetGameSnapshot(id)
	writeJSONResponse(w, http.StatusOK, map[string]any{"session": session})
}

// handleCreateSession turns a goal into a session. It does not start it.
func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	gd, err := s.gameDirector()
	if err != nil {
		writeAgentError(w, err)
		return
	}
	var req createSessionRequest
	if !decodeBody(w, r, &req) {
		return
	}
	// A preset is the normal path for the UI: one name instead of a config
	// assembled field by field.
	if req.Preset != "" {
		if !isKnownPreset(req.Preset) {
			writeJSONResponse(w, http.StatusBadRequest, map[string]any{
				"error": "unknown preset: " + req.Preset + " (GET /api/v1/presets lists them)",
			})
			return
		}
		session, err := gd.CreateGame(game.GetGameConfigPreset(req.Preset))
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "not ready") {
				status = http.StatusServiceUnavailable
			}
			writeJSONResponse(w, status, map[string]any{"error": err.Error()})
			return
		}
		writeJSONResponse(w, http.StatusCreated, map[string]any{"session": *session})
		return
	}

	if req.GameType == "" {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"error": "gameType or preset is required"})
		return
	}

	cfg := game.GameConfig{
		GameType:       game.GameType(req.GameType),
		GameMode:       game.GameMode(req.GameMode),
		GameDifficulty: game.GameDifficulty(req.Difficulty),
		GameName:       req.GameName,
		DurationMs:     req.DurationMs,
		TargetEdges:    req.TargetEdges,
		TargetScore:    req.TargetScore,
	}
	session, err := gd.CreateGame(cfg)
	if err != nil {
		// "not ready" is the agent being down, not bad input from the client.
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "not ready") {
			status = http.StatusServiceUnavailable
		}
		writeJSONResponse(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSONResponse(w, http.StatusCreated, map[string]any{"session": *session})
}

func (s *Server) handleStartSession(w http.ResponseWriter, r *http.Request) {
	gd, id, ok := s.sessionFor(w, r)
	if !ok {
		return
	}
	err := gd.StartGame(id)
	if err == nil {
		// After the engine accepted it, so a refused start leaves no trace
		// of a run that did not happen.
		if r := s.recorderOrNil(); r != nil {
			r.SessionStarted(id, map[string]interface{}{"startedVia": "api"})
		}
		// Only after the engine accepted the start, so a refused start does
		// not lock the ceilings down.
		s.setSessionActive(true)
	}
	writeTransitionResult(w, gd, id, err)
}

// handlePauseSession passes manual = true: a pause arriving over the API is
// always a person pressing a button, never the engine pausing itself.
func (s *Server) handlePauseSession(w http.ResponseWriter, r *http.Request) {
	gd, id, ok := s.sessionFor(w, r)
	if !ok {
		return
	}
	err := gd.PauseGame(id, true)
	if err == nil {
		s.pauseSealMonitor()
	}
	writeTransitionResult(w, gd, id, err)
}

func (s *Server) handleResumeSession(w http.ResponseWriter, r *http.Request) {
	gd, id, ok := s.sessionFor(w, r)
	if !ok {
		return
	}
	err := gd.ResumeGame(id)
	if err == nil {
		s.resumeSealMonitor()
	}
	writeTransitionResult(w, gd, id, err)
}

// handleEndSession ends a session. It is not an emergency stop: the physical
// button and the separate e-stop binary are the only emergency control.
func (s *Server) handleEndSession(w http.ResponseWriter, r *http.Request) {
	gd, id, ok := s.sessionFor(w, r)
	if !ok {
		return
	}
	var req struct {
		Outcome string `json:"outcome"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if !isKnownOutcome(req.Outcome) {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{
			"error": "outcome must be one of: victory, defeat, timeout, surrender, error, interrupted, incomplete",
		})
		return
	}
	err := gd.EndGame(id, game.GameOutcome(req.Outcome))
	if err == nil {
		if r := s.recorderOrNil(); r != nil {
			r.SessionEnded(id)
		}
		// Release the ceilings only on a clean end, or a failed end would
		// leave them editable while the hardware is still running.
		s.setSessionActive(false)
	}
	writeTransitionResult(w, gd, id, err)
}

// safetyGuardian returns the registered guardian, or nil if there is none.
//
// The guardian is told when a session starts and ends so its down-only
// ceiling rule can engage. Without this the rule is dead code: sessionActive
// would be permanently false in the shipped binary and a safety ceiling could
// be raised mid-session, which is the one change that can injure someone.
func (s *Server) safetyGuardian() *safety.SafetyGuardianAgent {
	s.mu.RLock()
	orch := s.orchestrator
	s.mu.RUnlock()
	if orch == nil {
		return nil
	}
	a, ok := orch.GetAgent(safetyGuardianID)
	if !ok {
		return nil
	}
	g, _ := a.(*safety.SafetyGuardianAgent)
	return g
}

// setSessionActive tells the guardian a session started or ended. A missing
// guardian is not an error here: the control endpoints must keep working on a
// harness assembled without one, and the guardian is not the e-stop.
func (s *Server) setSessionActive(active bool) {
	if g := s.safetyGuardian(); g != nil {
		g.SetSessionActive(active)
	}
	// The seal monitor runs with the SESSION, not with the server.
	//
	// At rest, with no cup attached, the AVL reads about atmosphere - and the
	// monitor reads atmosphere as a failing seal. Started at boot it would
	// close the vent and run the pump on an empty machine, so it starts here
	// and stops when the session ends.
	if m := s.sealMonitor(); m != nil {
		var err error
		if active {
			err = m.Start()
		} else {
			err = m.Stop()
		}
		if err != nil {
			log.Printf("api: seal monitor (active=%v): %v", active, err)
		}
	}
}

// pauseSealMonitor and resumeSealMonitor follow a paused session. A paused
// session is still a sealed one - the cup is attached and the vacuum is
// standing - so the monitor pauses rather than standing down.
func (s *Server) pauseSealMonitor() {
	if m := s.sealMonitor(); m != nil {
		m.Pause()
	}
}

func (s *Server) resumeSealMonitor() {
	if m := s.sealMonitor(); m != nil {
		m.Resume()
	}
}

// isKnownOutcome guards the permanent record: EndGame writes whatever string
// it is given into the session history and the statistics.
func isKnownOutcome(o string) bool {
	switch game.GameOutcome(o) {
	case game.OutcomeVictory, game.OutcomeDefeat, game.OutcomeTimeout,
		game.OutcomeSurrender, game.OutcomeError, game.OutcomeInterrupted,
		game.OutcomeIncomplete:
		return true
	}
	return false
}

// handleKnowledge reports what the server remembers.
//
// Root main.go served GET /api/knowledge and nothing here replaced it, so
// the one persistent store in the repo became unreadable when that entry
// point stopped being run.
//
// "recording" is the field that matters. go-sqlite3 needs cgo, so a binary
// cross-compiled with CGO_ENABLED=0 serves this endpoint perfectly and
// stores nothing; reporting an empty set would read exactly like an empty
// database. It says which it is.
func (s *Server) handleKnowledge(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"recording": false}

	if rec := s.recorderOrNil(); rec != nil {
		out["recording"] = true
		if st, ok := rec.(RecorderStats); ok {
			nodes, events := st.Stats()
			out["nodes"] = nodes
			out["events"] = events
		}
	} else {
		out["note"] = "this build is not persisting anything; sessions are forgotten on exit"
	}

	writeJSONResponse(w, http.StatusOK, out)
}

// handleSystem reports agent liveness, message bus counters and host
// vitals.
//
// Root main.go served GET /api/messagebus, a raw dump of bus counters, and
// nothing here replaced it. cmd/server builds a SystemMonitor that collects
// those counters and more, and flags dropped messages as problems — but
// nothing exposed it, so the richer thing was unreachable while the poorer
// one was the only readable thing.
//
// "monitored" is the field that matters. Reporting ok:true from a server
// with no monitor wired would be a healthy verdict on a question nobody
// asked, which is the same class of lie as an empty database reading as an
// empty one.
func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	f := s.systemHealthOrNil()
	if f == nil {
		writeJSONResponse(w, http.StatusOK, map[string]any{
			"monitored": false,
			"note":      "no system monitor is wired; nothing is watching agent liveness or the bus",
		})
		return
	}
	writeJSONResponse(w, http.StatusOK, map[string]any{
		"monitored": true,
		"health":    f(),
	})
}
