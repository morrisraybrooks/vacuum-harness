package main

import (
	"encoding/json"
	"net/http"

	"github.com/morris/vacuum-agents/harness"
)

// The console's controls.
//
// THE PAGE THIS MACHINE IS PLAYED ON HAD NO BUTTONS — only "Start session"
// and "Send". Halting meant typing the word "stop" into the chat box,
// mid-session, and waiting for a model round trip to notice it.
//
// Every handler here acts on the session DIRECTLY. None of them calls the
// LLM, so they work while a turn is in flight and while the model is
// unreachable — which is exactly when they are most needed.

// sessionOf reads session_id from the body or the query and finds it.
func sessionOf(mgr *harness.Manager, r *http.Request, body any) (*harness.Session, bool) {
	id := r.URL.Query().Get("session_id")
	if id == "" && body != nil {
		_ = json.NewDecoder(r.Body).Decode(body)
	}
	if id == "" {
		if m, ok := body.(*ctlBody); ok {
			id = m.SessionID
		}
	}
	if id == "" {
		return nil, false
	}
	return mgr.Get(id)
}

type ctlBody struct {
	SessionID string `json:"session_id"`
	Paused    bool   `json:"paused"`
}

// handleStop is the STOP button: end the session, vent the machine.
func handleStop(mgr *harness.Manager, mem *chatMemory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		var body ctlBody
		s, ok := sessionOf(mgr, r, &body)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such session"})
			return
		}
		turn := s.Stop("stopped from the console")
		mem.Ended(s.ID, outcomeOf(s, "stop button"))
		writeJSON(w, http.StatusOK, map[string]any{
			"stopped": true,
			"text":    turn.Text,
		})
	}
}

// handlePause holds the machine at rest, or lets it run again.
func handlePause(mgr *harness.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		var body ctlBody
		s, ok := sessionOf(mgr, r, &body)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such session"})
			return
		}
		if body.Paused {
			s.Pause()
		} else {
			s.Resume()
		}
		writeJSON(w, http.StatusOK, map[string]any{"paused": s.Paused()})
	}
}

// handleStatus reports what the machine is doing right now.
//
// An unknown session is a 404, NEVER a zeroed body: a status of level 0 and
// paused false reads exactly like a machine sitting safely at rest, and
// that is the one lie this endpoint must not tell.
func handleStatus(mgr *harness.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, ok := sessionOf(mgr, r, nil)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such session"})
			return
		}
		p := s.Progress()
		plan := s.Plan()
		writeJSON(w, http.StatusOK, map[string]any{
			"level": s.CurrentLevel(),
			// Peak as well as now. The live level is the truth, but in
			// dry-run the actions complete instantly, so "now" reads 0.00
			// between turns and the readout tells you nothing about what
			// just happened. Peak is what the session has actually reached.
			"peak": s.Peak(),
			// The word that is armed, so the console can show it rather
			// than leaving the user to remember what they said.
			"safeword":   s.Safeword(),
			"endReason":  s.EndReason(),
			"endDetail":  s.EndDetail(),
			"cap":        s.Cap(),
			"userLimit":  s.UserLimit(),
			"paused":     s.Paused(),
			"done":       s.Done(),
			"live":       s.Live(),
			"planning":   s.Planning(),
			"penalizing": s.Penalizing(),
			"orgasms":    p.Orgasms,
			"edges":      p.Edges,
			"phase":      plan.Phase,
			"mood":       plan.Mood,
		})
	}
}
