package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/morris/vacuum-agents/harness"
)

// patternRow is one row of the Patterns tab.
//
// Every number in it is rendered from harness.ProfileFor, never typed here.
// A sidebar label is exactly where a stale number survives for a year: edit
// modes.go, forget the rail, and the picker keeps advertising the old figure.
type patternRow struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Zone   string `json:"zone"`   // which chamber it drives
	Detail string `json:"detail"` // the numbers, in the shape they actually run
}

// patternTitles are the human names. Only the words live here; the figures
// come from the profile.
var patternTitles = map[harness.Mode]string{
	harness.ModeHold:         "Hold",
	harness.ModeEngorgeClit:  "Engorge · clitoris",
	harness.ModeEngorgeLabia: "Engorge · labia",
	harness.ModePulse:        "Pulse",
	harness.ModeAlternating:  "Alternating",
}

// patternDetail describes a profile in the shape it actually runs.
//
// A cycling pattern is NEVER described as a single pressure. That is the
// whole finding behind the engorgement rework: the shape matters more than
// the number, and a row reading "50 mmHg" for a hold-release cycle teaches
// the wrong thing before the session even starts.
func patternDetail(p harness.Profile) string {
	switch {
	case p.Cycles > 0:
		return fmt.Sprintf("%.0f→%.0f mmHg · %d cycles of %.0fs hold, %.0fs rest",
			p.FirstPeak, p.High, p.Cycles, p.DwellSec, p.RestSec)
	case p.Hz > 0:
		return fmt.Sprintf("%.0f–%.0f mmHg at %.0f Hz", p.Low, p.High, p.Hz)
	case p.DwellSec > 0:
		return fmt.Sprintf("%.0f–%.0f mmHg, %.1fs each way", p.Low, p.High, p.DwellSec)
	default:
		return fmt.Sprintf("%.0f mmHg, steady", p.High)
	}
}

// patternCatalog builds the picker's rows, in AllModes order.
func patternCatalog() []patternRow {
	modes := harness.AllModes()
	rows := make([]patternRow, 0, len(modes))
	for _, m := range modes {
		p, err := harness.ProfileFor(m)
		if err != nil {
			// A mode in AllModes with no profile is a programming error, not
			// a user error. Show it rather than dropping the row silently:
			// a picker quietly one row short is worse than an ugly one.
			rows = append(rows, patternRow{Key: string(m), Title: string(m), Zone: "?", Detail: "unavailable"})
			continue
		}
		title := patternTitles[m]
		if title == "" {
			title = string(m)
		}
		rows = append(rows, patternRow{
			Key:    string(m),
			Title:  title,
			Zone:   string(p.Zone),
			Detail: patternDetail(p),
		})
	}
	return rows
}

func handlePatterns(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"patterns": patternCatalog()})
}

// validatePattern is the boundary between the page and the session.
//
// The UI is the least trustworthy part of this program: it is cached, it is
// editable in a console, and a page loaded before a rename keeps asking for
// the old name. Nothing from it reaches a session without passing here.
func validatePattern(name string) (harness.Mode, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", fmt.Errorf("no pattern named")
	}
	m, err := harness.ModeFor(n)
	if err != nil {
		// ModeFor already explains the "engorge" split; pass its wording
		// through rather than flattening it to "unknown pattern".
		return "", err
	}
	return m, nil
}

// patternAsk is what the Planner receives when a preset is clicked.
//
// It carries the NUMBERS, not just the name. Decision 1 routes a preset
// through the Planner rather than at hardware, and decision 2 has the Planner
// fit it to the game's cap like anything else — neither is possible if all it
// gets is the word "pulse". The shape goes with it for the same reason the
// picker shows it: a cycle asked for as a pressure comes back as a pressure.
func patternAsk(m harness.Mode) string {
	p, err := harness.ProfileFor(m)
	if err != nil {
		return fmt.Sprintf("Switch to the %s pattern.", m)
	}
	return fmt.Sprintf(
		"Switch to the %s pattern on the %s: %s. Replan around it now, fitted to whatever cap is already in force. "+
			"If the tank or the game's ceiling will not carry it, say so plainly and run what it will carry instead.",
		m, p.Zone, patternDetail(p))
}

// handlePattern applies a preset to a live session by replanning, per the
// settled decisions: a preset goes to the Planner and becomes a plan (1), the
// Planner fits it to the cap (2), and clicking one mid-session replans
// immediately (3). It never reaches hardware directly, so no pattern can
// race the Operator.
func handlePattern(mgr *harness.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			SessionID string `json:"session_id"`
			Pattern   string `json:"pattern"`
		}
		// Parse failure and missing fields are one refusal. A partial parse
		// must not fall through to a session the way handleNew's once did.
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.SessionID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session_id and pattern required"})
			return
		}
		m, err := validatePattern(body.Pattern)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		// Check the session exists BEFORE spending a model call on it.
		sess, ok := mgr.Get(body.SessionID)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "session is no longer available"})
			return
		}
		// Record it on the session BEFORE the ask, so the Operator's own
		// prompt carries the playbook on the very turn that answers this.
		// Setting it afterwards would leave the first turn — the one that
		// actually starts the preset — running without it.
		if err := sess.SetActivePattern(m); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), harness.TurnBudgetSeconds*time.Second)
		defer cancel()
		turn, err := mgr.Send(ctx, body.SessionID, patternAsk(m))
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		s, ok := mgr.Get(body.SessionID)
		if !ok {
			writeJSON(w, http.StatusGone, map[string]string{"error": "session is no longer available"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"turn":    turn,
			"plan":    s.Plan(),
			"pattern": string(m),
			"live":    s.Live(),
			"done":    s.Done(),
		})
	}
}
