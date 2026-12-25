package game

import "testing"

// EVERY PRESET MUST SAY WHETHER CONSEQUENCES RUN.
//
// The presets are fresh GameConfig literals, so every field they do not
// list takes the zero value — and EnableConsequences is a bool. While
// nothing read it that was invisible. The moment the consequence path
// started consulting it (2026-12-25), it meant consequences were switched
// OFF in all seven games: no punishment or reward would reach the hardware
// in any of them.
//
// Caught by running the UI, not by the suite: the unit tests used
// DefaultGameConfig, which sets it true, and an explicit false. Neither
// asked what the PRESETS carry.
//
// true throughout is what the machine did before the field was read, so
// this preserves the behaviour rather than quietly changing it. A preset
// that wants them off must say so here, deliberately.
func TestEveryPresetStatesWhetherConsequencesRun(t *testing.T) {
	want := map[string]bool{
		"free_play":      true,
		"easy":           true,
		"edge_training":  true,
		"denial":         true,
		"orgasm_control": true,
		"endurance":      true,
		"ruination":      true,
	}

	for name, expect := range want {
		got := GetGameConfigPreset(name).EnableConsequences
		if got != expect {
			t.Errorf("preset %q: EnableConsequences = %v, want %v — a preset that does not "+
				"state it inherits false from the zero value and silently runs no consequences",
				name, got, expect)
		}
	}
}

// AND AN UNKNOWN NAME MUST NOT FALL BACK TO SILENCE EITHER. The default is
// where an unrecognised preset lands, so it carries the same answer.
func TestTheDefaultConfigRunsConsequences(t *testing.T) {
	if !DefaultGameConfig().EnableConsequences {
		t.Error("DefaultGameConfig does not run consequences")
	}
	if !GetGameConfigPreset("no_such_preset").EnableConsequences {
		t.Error("an unrecognised preset name falls back to a config that runs no consequences")
	}
}
