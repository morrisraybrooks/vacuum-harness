package game

import "testing"

// FREE PLAY HAD NO PRESET AT ALL. core.GameTypeFreePlay existed as a
// constant and nothing built it; the /live page's "Free Play" button started
// the "easy" preset, which is TypeEdgeTraining with AllowOrgasms false. So
// the agent side's free play was edge training that denied you, exactly like
// the harness side's was.
func TestFreePlayHasItsOwnType(t *testing.T) {
	if TypeFreePlay != "free_play" {
		t.Errorf("TypeFreePlay = %q, want free_play", TypeFreePlay)
	}
}

func TestFreePlayPresetIsNotEdgeTraining(t *testing.T) {
	cfg := GetGameConfigPreset("free_play")
	if cfg.GameType == TypeEdgeTraining {
		t.Fatal("the free play preset is still edge training")
	}
	if cfg.GameType != TypeFreePlay {
		t.Errorf("free play preset built a %q game", cfg.GameType)
	}
}

// The one thing free play must not do is deny.
func TestFreePlayAllowsOrgasms(t *testing.T) {
	cfg := GetGameConfigPreset("free_play")
	if !cfg.AllowOrgasms {
		t.Error("free play forbids orgasms, which is what broke it in the first place")
	}
	if cfg.OrgasmPenalty != "" && cfg.OrgasmPenalty != "none" {
		t.Errorf("free play penalises orgasms: %q", cfg.OrgasmPenalty)
	}
}

// No rules, no targets, nothing to win or lose. "No rules. Just set a goal
// and play."
func TestFreePlayHasNoRulesOrTargets(t *testing.T) {
	cfg := GetGameConfigPreset("free_play")
	if cfg.EnableRules {
		t.Error("free play enables rules")
	}
	if cfg.TargetEdges != 0 {
		t.Errorf("free play has a target of %d edges", cfg.TargetEdges)
	}
	if cfg.TargetScore != 0 {
		t.Errorf("free play has a target score of %.0f", cfg.TargetScore)
	}
}

// Both spellings, like every other preset in this switch.
func TestFreePlayAnswersToBothNames(t *testing.T) {
	for _, name := range []string{"free_play", "freeplay", "free"} {
		if got := GetGameConfigPreset(name).GameType; got != TypeFreePlay {
			t.Errorf("preset %q built a %q game, not free play", name, got)
		}
	}
}

// A preset the director then refuses to run is not a preset.
func TestTheFreePlayPresetPassesValidation(t *testing.T) {
	d := &GameDirector{}
	if err := d.validateConfig(GetGameConfigPreset("free_play")); err != nil {
		t.Errorf("the free play preset does not validate: %v", err)
	}
}

// An unknown name must still fall back to the default, and that default
// must NOT be free play — a typo should not silently remove every limit.
func TestAnUnknownPresetDoesNotBecomeFreePlay(t *testing.T) {
	if got := GetGameConfigPreset("nonsense-xyz").GameType; got == TypeFreePlay {
		t.Error("an unrecognised preset name fell back to free play, dropping all limits")
	}
}

// Free play is open-ended: it ends when the user says so.
func TestFreePlayIsNotOnATimer(t *testing.T) {
	cfg := GetGameConfigPreset("free_play")
	if !cfg.UseInfiniteDuration {
		t.Error("free play runs on a fixed timer; it should end when the user ends it")
	}
}

// EnableRules WAS DECLARED, SET BY EVERY PRESET, AND NEVER READ.
//
// createRules appended its rules unconditionally, so a config with
// EnableRules false still got them — free play came back from the API with
// three enforced rules including rule_edge_target, an edge target in a game
// that has no targets. The field looked respected and was not, the same
// class of defect as the toLower stub.
func TestRulesOffMeansNoRules(t *testing.T) {
	d := &GameDirector{}
	cfg := GetGameConfigPreset("free_play")
	if cfg.EnableRules {
		t.Fatal("precondition: free play should have rules off")
	}
	if got := d.createRules(cfg); len(got) != 0 {
		t.Errorf("free play got %d rules with EnableRules false:", len(got))
		for _, r := range got {
			t.Errorf("   - %s (enabled=%v)", r.ID, r.Enabled)
		}
	}
}

// And rules on must still produce them, or the fix has just broken every
// game that depends on them.
func TestRulesOnStillProducesRules(t *testing.T) {
	d := &GameDirector{}
	cfg := GetGameConfigPreset("edge_training")
	if !cfg.EnableRules {
		t.Fatal("precondition: edge training should have rules on")
	}
	if got := d.createRules(cfg); len(got) == 0 {
		t.Error("edge training lost its rules")
	}
}
