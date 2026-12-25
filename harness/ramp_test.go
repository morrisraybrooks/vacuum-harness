package harness

import (
	"testing"
)

func rampSession(t *testing.T) *Session {
	t.Helper()
	s := NewGameSession("r", "", gameByKey(t, "free"), nil, NewLogExecutor(100), "")
	// These tests are about the RAMP, not about ceilings. A session with no
	// stated limit is now held at DefaultIntensityLimit, so without this
	// the ramp has nowhere to climb to and the test measures the cap
	// instead of the thing it was written for.
	s.SetUserLimit(1.0)
	return s
}

func level(t *testing.T, s *Session, want float64) float64 {
	t.Helper()
	res := s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": want}})
	if !res.OK {
		t.Fatalf("set_intensity %.2f refused: %s", want, res.Detail)
	}
	return num(res.Action.Params, "level")
}

// THE RAMP. A live free-play session went 0.20 -> 0.95 -> 1.00 in three
// turns and then fired set_intensity 1.0 with tens 1.0 in a single turn.
// The ceiling was never exceeded — free play's ceiling IS 1.0 — so a
// ceiling alone cannot catch this. What was missing was a limit on how FAST
// it climbs.
func TestIntensityCannotJumpStraightToFull(t *testing.T) {
	s := rampSession(t)
	got := level(t, s, 1.0)
	if got >= 1.0 {
		t.Errorf("intensity went straight to %.2f from cold", got)
	}
	if got > maxRampStep+0.001 {
		t.Errorf("first command reached %.2f, more than one ramp step (%.2f)", got, maxRampStep)
	}
}

// It must still GET there, just not at once.
func TestIntensityReachesFullOverSuccessiveCommands(t *testing.T) {
	s := rampSession(t)
	var last float64
	for i := 0; i < 20; i++ {
		last = level(t, s, 1.0)
		if last >= 0.999 {
			t.Logf("reached full after %d commands", i+1)
			return
		}
	}
	t.Errorf("intensity never reached full; stuck at %.2f", last)
}

// A DECREASE IS NEVER DELAYED. Ramping down is always safe, and a limiter
// that slowed a drop would be a safety defect, not a comfort feature.
func TestIntensityMayDropInstantly(t *testing.T) {
	s := rampSession(t)
	for i := 0; i < 10; i++ {
		level(t, s, 1.0)
	}
	if got := level(t, s, 0.1); got != 0.1 {
		t.Errorf("a drop to 0.10 was limited to %.2f", got)
	}
	if got := level(t, s, 0.0); got != 0.0 {
		t.Errorf("a drop to zero was limited to %.2f", got)
	}
}

// TENS is a separate channel. Climbing the vacuum must not quietly grant
// headroom to the electrical side.
func TestTensRampsOnItsOwnChannel(t *testing.T) {
	s := rampSession(t)
	for i := 0; i < 10; i++ {
		level(t, s, 1.0) // vacuum all the way up
	}
	res := s.execCapped(Action{Type: ActionTens,
		Params: map[string]any{"intensity": 1.0, "duration_ms": 1000}})
	if got := num(res.Action.Params, "intensity"); got > maxRampStep+0.001 {
		t.Errorf("tens went to %.2f on its first command despite its own ramp", got)
	}
}

// The ramp must never lift a game's ceiling: whichever is stricter wins.
func TestTheRampNeverLiftsTheGameCeiling(t *testing.T) {
	s := NewGameSession("r", "", gameByKey(t, "edge_training"), nil, NewLogExecutor(100), "")
	ceiling := s.Game.IntensityCeiling
	var last float64
	for i := 0; i < 30; i++ {
		last = level(t, s, 1.0)
	}
	if last > ceiling+0.001 {
		t.Errorf("the ramp climbed to %.2f, past edge training's %.2f ceiling", last, ceiling)
	}
}

// A pulse rides the same pump as set_intensity, so it ramps on that channel
// rather than being a way around it.
func TestAPulseCannotBypassTheRamp(t *testing.T) {
	s := rampSession(t)
	res := s.execCapped(Action{Type: ActionPulse,
		Params: map[string]any{"intensity": 1.0, "duration_ms": 5000}})
	if got := num(res.Action.Params, "intensity"); got > maxRampStep+0.001 {
		t.Errorf("a cold pulse delivered %.2f, bypassing the ramp", got)
	}
}
