package game

import "testing"

// EVERY PRESET WAS BEING IGNORED.
//
// GetGameConfigPreset starts with presetName = toLower(presetName), and the
// game package's toLower was a stub:
//
//	func toLower(s string) string {
//		return "" // Simplified
//	}
//
// It returned the empty string for every input, so presetName matched no
// case, so the switch fell to its default and EVERY preset returned
// DefaultGameConfig() — edge training with AllowOrgasms false. Asking for
// ruination got edge training. Asking for orgasm control, the one game that
// permits release, got edge training with release forbidden. The API listed
// six games and all six started the same one.
//
// This is why the agent side's free play looked like edge training: so did
// everything else.
func TestEveryPresetBuildsItsOwnGame(t *testing.T) {
	want := map[string]GameType{
		"free_play":       TypeFreePlay,
		"edge_training":   TypeEdgeTraining,
		"edgetraining":    TypeEdgeTraining,
		"denial":          TypeDenial,
		"denial_training": TypeDenial,
		"orgasm_control":  TypeOrgasmControl,
		"orgasmcontrol":   TypeOrgasmControl,
		"endurance":       TypeEndurance,
		"endurance_test":  TypeEndurance,
		"ruination":       TypeRuination,
		"ruin":            TypeRuination,
	}
	for name, typ := range want {
		if got := GetGameConfigPreset(name).GameType; got != typ {
			t.Errorf("preset %q built %q, want %q", name, got, typ)
		}
	}
}

// The names are case-insensitive, which is the whole reason toLower is
// called — and the reason the stub went unnoticed.
func TestPresetNamesAreCaseInsensitive(t *testing.T) {
	for _, name := range []string{"RUINATION", "Ruination", "rUiNaTiOn"} {
		if got := GetGameConfigPreset(name).GameType; got != TypeRuination {
			t.Errorf("preset %q built %q, want ruination", name, got)
		}
	}
}

// The presets differ from each other in the ways that matter. If they all
// collapse to one config again, this catches it.
func TestPresetsDifferFromOneAnother(t *testing.T) {
	ruin := GetGameConfigPreset("ruination")
	denial := GetGameConfigPreset("denial")
	control := GetGameConfigPreset("orgasm_control")

	if !control.AllowOrgasms {
		t.Error("orgasm control forbids orgasms — it is the game that permits them")
	}
	if denial.AllowOrgasms {
		t.Error("denial allows orgasms")
	}
	if ruin.DurationMs == denial.DurationMs && denial.DurationMs == control.DurationMs {
		t.Error("ruination, denial and orgasm control all share one duration — the presets have collapsed again")
	}
}

// toLower itself, directly. The stub passed every test in the package
// because nothing tested it.
func TestToLowerActuallyLowercases(t *testing.T) {
	cases := map[string]string{
		"RUINATION":     "ruination",
		"Edge_Training": "edge_training",
		"free":          "free",
		"":              "",
	}
	for in, want := range cases {
		if got := toLower(in); got != want {
			t.Errorf("toLower(%q) = %q, want %q", in, got, want)
		}
	}
}
