package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/morris/vacuum-agents/game"
)

// gameDirectorID is the agent ID registered in cmd/server/main.go.
const gameDirectorID = "game_director"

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

	session := gd.GetCurrentGame()
	if session == nil {
		writeJSONResponse(w, http.StatusOK, map[string]any{"active": false})
		return
	}
	writeJSONResponse(w, http.StatusOK, map[string]any{"active": true, "session": session})
}

// createSessionRequest is the body of POST /api/v1/session/create.
type createSessionRequest struct {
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
	if _, ok := gd.GetGame(id); !ok {
		writeJSONResponse(w, http.StatusNotFound, map[string]any{"error": "no such session: " + id})
		return nil, "", false
	}
	return gd, id, true
}

// writeTransitionResult maps a GameDirector transition error onto a response.
// A refused transition is 409: the request was well formed and the session
// exists, but the session is not in a state that allows it.
func writeTransitionResult(w http.ResponseWriter, gd *game.GameDirector, id string, err error) {
	if err != nil {
		writeJSONResponse(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	session, _ := gd.GetGame(id)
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
	if req.GameType == "" {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"error": "gameType is required"})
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
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSONResponse(w, http.StatusCreated, map[string]any{"session": session})
}

func (s *Server) handleStartSession(w http.ResponseWriter, r *http.Request) {
	gd, id, ok := s.sessionFor(w, r)
	if !ok {
		return
	}
	writeTransitionResult(w, gd, id, gd.StartGame(id))
}

// handlePauseSession passes manual = true: a pause arriving over the API is
// always a person pressing a button, never the engine pausing itself.
func (s *Server) handlePauseSession(w http.ResponseWriter, r *http.Request) {
	gd, id, ok := s.sessionFor(w, r)
	if !ok {
		return
	}
	writeTransitionResult(w, gd, id, gd.PauseGame(id, true))
}

func (s *Server) handleResumeSession(w http.ResponseWriter, r *http.Request) {
	gd, id, ok := s.sessionFor(w, r)
	if !ok {
		return
	}
	writeTransitionResult(w, gd, id, gd.ResumeGame(id))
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
	if req.Outcome == "" {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"error": "outcome is required"})
		return
	}
	writeTransitionResult(w, gd, id, gd.EndGame(id, game.GameOutcome(req.Outcome)))
}
