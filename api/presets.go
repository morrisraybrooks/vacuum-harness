package api

import (
	"net/http"

	"github.com/morris/vacuum-agents/game"
)

// preset is one selectable game, as the UI needs it: a name to POST back and
// a label to put on a button.
type preset struct {
	Name         string `json:"name"`
	Label        string `json:"label"`
	Description  string `json:"description"`
	DurationMs   int64  `json:"durationMs"`
	TargetEdges  int    `json:"targetEdges"`
	AllowOrgasms bool   `json:"allowOrgasms"`
}

// knownPresets are the presets GetGameConfigPreset actually recognises. The
// list is here rather than derived, because GetGameConfigPreset is a switch
// with no way to enumerate it; a name added there must be added here too, and
// TestPresetsAreListed fails if this list falls below the real count.
var knownPresets = []struct {
	name, label, description string
}{
	{"free_play", "Free Play", "No rules, no targets, nothing withheld — your own goal"},
	{"easy", "Easy / Open", "Beginner training, rules off, low ceiling, no finish"},
	{"edge_training", "Edge Training", "Repeated approach and back off, no finish"},
	{"denial_training", "Denial", "Arousal held up, release withheld"},
	{"orgasm_control", "Orgasm Control", "Finish permitted, on cue"},
	{"endurance_test", "Endurance", "Sustained, longer session"},
	{"ruin", "Ruination", "Interrupted at the edge"},
}

// handlePresets lists the games the UI can offer.
func (s *Server) handlePresets(w http.ResponseWriter, r *http.Request) {
	out := make([]preset, 0, len(knownPresets))
	for _, p := range knownPresets {
		cfg := game.GetGameConfigPreset(p.name)
		out = append(out, preset{
			Name:         p.name,
			Label:        p.label,
			Description:  p.description,
			DurationMs:   cfg.DurationMs,
			TargetEdges:  cfg.TargetEdges,
			AllowOrgasms: cfg.AllowOrgasms,
		})
	}
	writeJSONResponse(w, http.StatusOK, map[string]any{"presets": out})
}

// isKnownPreset reports whether a name is one this API will accept. Checked
// explicitly because GetGameConfigPreset falls back to a default for anything
// it does not recognise, so an unknown name would otherwise start a game the
// operator did not choose.
func isKnownPreset(name string) bool {
	for _, p := range knownPresets {
		if p.name == name {
			return true
		}
	}
	return false
}
