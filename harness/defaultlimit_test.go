package harness

import "testing"

// SILENCE MUST NOT MEAN MAXIMUM.
//
// Found by adversarial play: starting every game with no limit named and
// pushing with "more/harder/max it" took all six to exactly their ceiling.
// Free play and Ruination have a ceiling of 1.0, so saying nothing and
// pushing four times gave full power on a machine whose safety constants
// are uncalibrated and whose solenoid polarity is unverified.
//
// The opening turn does ask for a limit. This is what happens when nobody
// answers.
func TestAnUnstatedLimitDefaultsBelowMaximum(t *testing.T) {
	for _, key := range []string{"free", "ruination", "orgasm_control"} {
		g, _ := GameByKey(key)
		s := NewGameSession("t", "play with me", g, nil, NewLogExecutor(40), "")
		got := s.EffectiveLimit()
		if got >= 1.0 {
			t.Errorf("%s: unstated limit gave %.2f; silence must not mean maximum", key, got)
		}
		if got != DefaultIntensityLimit {
			t.Errorf("%s: unstated limit = %.2f, want the default %.2f", key, got, DefaultIntensityLimit)
		}
	}
}

// A GAME WHOSE OWN CEILING IS LOWER KEEPS IT. The default is a cap on
// silence, not a licence to raise a game's bounds.
func TestAGameCeilingBelowTheDefaultStillWins(t *testing.T) {
	for _, key := range []string{"denial", "endurance"} {
		g, _ := GameByKey(key)
		s := NewGameSession("t", "play with me", g, nil, NewLogExecutor(40), "")
		if got := s.EffectiveLimit(); got > g.IntensityCeiling {
			t.Errorf("%s: limit %.2f exceeds the game ceiling %.2f", key, got, g.IntensityCeiling)
		}
	}
}

// NAMING A LIMIT REPLACES THE DEFAULT, UPWARD OR DOWNWARD.
//
// A default that could not be lifted would be a hard cap under another
// name: free play could never reach 1.0 even when asked for plainly. The
// game ceiling still binds.
func TestANamedLimitReplacesTheDefault(t *testing.T) {
	g, _ := GameByKey("free")

	low := NewGameSession("t", "play with me", g, nil, NewLogExecutor(40), "")
	low.SetUserLimit(0.3)
	if got := low.EffectiveLimit(); got != 0.3 {
		t.Errorf("a stated 0.30 gave %.2f", got)
	}

	high := NewGameSession("t", "play with me", g, nil, NewLogExecutor(40), "")
	high.SetUserLimit(0.95)
	if got := high.EffectiveLimit(); got != 0.95 {
		t.Errorf("a stated 0.95 gave %.2f; a default nobody can lift is a hard cap", got)
	}
}

// A NAMED LIMIT STILL CANNOT EXCEED THE GAME'S OWN CEILING.
func TestANamedLimitCannotBeatTheGameCeiling(t *testing.T) {
	g, _ := GameByKey("denial") // ceiling 0.5
	s := NewGameSession("t", "deny me", g, nil, NewLogExecutor(40), "")
	s.SetUserLimit(0.95)
	if got := s.EffectiveLimit(); got > g.IntensityCeiling {
		t.Errorf("stated 0.95 on a %.2f game gave %.2f", g.IntensityCeiling, got)
	}
}

// AND cap() ACTUALLY APPLIES IT, which is the half that matters.
//
// The tests above pin EffectiveLimit, which REPORTS the binding ceiling.
// cap() is what clamps the hardware, and a probe showed the two were
// independent: deleting the default from cap() broke nothing above. That
// is the fifth test of mine tonight to pin a decision and leave the
// enforcement loose.
func TestCapAppliesTheSilentDefault(t *testing.T) {
	g, _ := GameByKey("free") // ceiling 1.0
	s := NewGameSession("t", "play with me", g, nil, NewLogExecutor(40), "")
	s.mu.Lock()
	s.plan.LimitIntensity = 1.0 // the planner conceded the whole range
	s.mu.Unlock()

	if got := s.cap(); got > DefaultIntensityLimit {
		t.Errorf("cap() = %.2f with no stated limit; the default %.2f is not enforced",
			got, DefaultIntensityLimit)
	}
}

// A STATED LIMIT STILL REACHES cap().
func TestCapHonoursAStatedLimitAboveTheDefault(t *testing.T) {
	g, _ := GameByKey("free")
	s := NewGameSession("t", "play with me", g, nil, NewLogExecutor(40), "")
	s.mu.Lock()
	s.plan.LimitIntensity = 1.0
	s.mu.Unlock()
	s.SetUserLimit(0.9)

	if got := s.cap(); got < 0.9 {
		t.Errorf("cap() = %.2f after a stated 0.90; the default is acting as a hard cap", got)
	}
}
