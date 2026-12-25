package harness

import (
	"strings"
	"testing"
	"time"
)

func runSession(t *testing.T) *Session {
	t.Helper()
	var free Game
	for _, g := range Games {
		if g.Key == "free" {
			free = g
		}
	}
	s := NewGameSession("c", "make me come", free, nil, NewLogExecutor(40), "")
	s.mu.Lock()
	s.planning = false
	s.rampStep = 0 // this file is about run length, not the ramp
	s.mu.Unlock()
	return s
}

// openRunOf backdates an open run so a long draw can be tested without
// waiting for one. Same package, so the duty's own fields are reachable.
func openRunOf(s *Session, d time.Duration) {
	s.duty.mu.Lock()
	defer s.duty.mu.Unlock()
	s.duty.running = true
	s.duty.level = 0.85
	s.duty.since = time.Now().Add(-d)
	s.duty.until = time.Time{}
	s.duty.committed = false
}

func stimOf(level float64) Action {
	return Action{Type: ActionSetIntensity, Params: map[string]interface{}{"level": level}}
}

// THE PER-PULSE CAP DID NOT BOUND A CHAIN OF PULSES. Capping one burst at
// 30s left four legal bursts back to back as two minutes of continuous
// draw, which is what a live turn actually did at 0.85-0.9. Duty.Continuous
// measured the run and the planner was TOLD it, but nothing enforced it.
func TestALongContinuousRunRefusesStimulation(t *testing.T) {
	s := runSession(t)
	openRunOf(s, time.Duration(maxContinuousSec+10)*time.Second)

	res := s.execCapped(stimOf(0.8))
	if res.OK {
		t.Error("stimulation ran on top of an over-long continuous draw")
	}
	if !strings.Contains(strings.ToLower(res.Detail), "rest") {
		t.Errorf("refused without saying it is a rest: %q", res.Detail)
	}
}

// AND THE MACHINE ACTUALLY RESTS. Refusing the next action is not enough on
// its own: a held level persists, so the run that triggered the gate would
// go right on drawing while each new request bounced off it. The gate has
// to put the level down itself.
func TestHittingTheLimitBringsTheLevelDown(t *testing.T) {
	s := runSession(t)
	openRunOf(s, time.Duration(maxContinuousSec+10)*time.Second)

	s.execCapped(stimOf(0.8))

	if got := s.duty.Continuous(time.Now()); got != 0 {
		t.Errorf("the run is still open at %s after the gate fired", got)
	}
}

// THE ONE-ZERO-WRITE BYPASS. Duty.Level(now, 0) clears running, so
// Continuous reports zero the instant anything writes a 0. Without a rest
// WINDOW the gate is defeated by the cheapest possible move: drive to the
// limit, write one 0, drive again on a fresh run, for ever.
func TestAZeroWriteDoesNotBuyAFreshRun(t *testing.T) {
	s := runSession(t)
	openRunOf(s, time.Duration(maxContinuousSec+10)*time.Second)

	s.execCapped(stimOf(0.8)) // trips the gate and rests the machine
	s.execCapped(stimOf(0))   // the bypass: a zero-write clears Continuous

	if got := s.duty.Continuous(time.Now()); got != 0 {
		t.Fatalf("precondition: the run should read as zero, got %s", got)
	}
	res := s.execCapped(stimOf(0.9))
	if res.OK {
		t.Error("a zero-write bought a fresh run straight back at full level")
	}
}

// THE REST ENDS. A gate that never reopens is a broken session, not a safe
// one.
func TestTheRestEndsAndStimulationResumes(t *testing.T) {
	s := runSession(t)
	openRunOf(s, time.Duration(maxContinuousSec+10)*time.Second)
	s.execCapped(stimOf(0.8))

	s.mu.Lock()
	s.restUntil = time.Now().Add(-time.Second) // the rest has run its course
	s.mu.Unlock()

	if res := s.execCapped(stimOf(0.8)); !res.OK {
		t.Errorf("stimulation still refused after the rest ended: %q", res.Detail)
	}
}

// A SHORT RUN IS NOT GATED.
func TestAShortRunIsNotGated(t *testing.T) {
	s := runSession(t)
	openRunOf(s, 20*time.Second)

	if res := s.execCapped(stimOf(0.8)); !res.OK {
		t.Errorf("a 20s run was gated: %q", res.Detail)
	}
}

// COMING DOWN AND VENTING ARE NEVER GATED BY A REST — the same rule the
// goal gate follows, and for the same reason: a rest that blocked the way
// down would hold the machine up.
func TestARestNeverBlocksComingDownOrVenting(t *testing.T) {
	s := runSession(t)
	openRunOf(s, time.Duration(maxContinuousSec+10)*time.Second)
	s.execCapped(stimOf(0.8)) // into the rest

	if res := s.execCapped(stimOf(0)); !res.OK {
		t.Errorf("coming down was refused during a rest: %q", res.Detail)
	}
	if res := s.execCapped(Action{Type: ActionEndSession}); !res.OK {
		t.Errorf("the vent was refused during a rest: %q", res.Detail)
	}
}

// Talking is not stimulation, and a rest is a good moment for it.
func TestARestDoesNotSilenceTheMachine(t *testing.T) {
	s := runSession(t)
	openRunOf(s, time.Duration(maxContinuousSec+10)*time.Second)
	s.execCapped(stimOf(0.8))

	res := s.execCapped(Action{Type: ActionSpeak, Params: map[string]interface{}{"text": "breathe"}})
	if !res.OK {
		t.Errorf("speaking was refused during a rest: %q", res.Detail)
	}
}

// A pulse is stimulation too, so it is gated the same way.
func TestAPulseIsGatedByTheRest(t *testing.T) {
	s := runSession(t)
	openRunOf(s, time.Duration(maxContinuousSec+10)*time.Second)
	s.execCapped(stimOf(0.8))

	res := s.execCapped(Action{Type: ActionPulse, Params: map[string]interface{}{
		"intensity": 0.7, "duration_ms": 2000.0}})
	if res.OK {
		t.Error("a pulse ran during a forced rest")
	}
}
