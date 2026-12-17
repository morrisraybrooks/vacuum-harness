package api

import (
	"errors"
	"fmt"
	"net/http"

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
