package harness

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/hardware/adc"
)

// pinned returns a supervisor already sitting on the given rung.
func pinned(t *testing.T, r Rung, mmHg float64) *Supervisor {
	t.Helper()
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	s.mu.Lock()
	s.rung, s.last, s.reason = r, Sample{MmHg: mmHg, Channel: 1, At: time.Now()}, "pinned for test"
	s.mu.Unlock()
	return s
}

// failExec reports every action as failed, standing in for a vent that did
// not confirm.
type failExec struct{ acts []Action }

func (f *failExec) Live() bool { return true }
func (f *failExec) Execute(a Action) Result {
	f.acts = append(f.acts, a)
	return Result{Action: a, OK: false, Detail: "solenoid did not confirm"}
}

func TestBackedOffForcesTheCapToZero(t *testing.T) {
	rec := &recExec{}
	s := NewSession("p1", "goal", nil, rec, "")
	s.SetSupervisor(pinned(t, RungBackedOff, 62))

	res := s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.8}})

	if len(rec.acts) != 1 {
		t.Fatalf("executor saw %d actions, want 1", len(rec.acts))
	}
	if got := num(rec.acts[0].Params, "level"); got != 0 {
		t.Errorf("executed level = %v, want 0 while backed off", got)
	}
	if !strings.Contains(res.Detail, "capped") {
		t.Errorf("Detail = %q, want the clamp reported", res.Detail)
	}
}

func TestStoppingRefusesTheActionAndEndsTheSession(t *testing.T) {
	rec := &recExec{}
	s := NewSession("p2", "goal", nil, rec, "")
	s.SetSupervisor(pinned(t, RungStopping, 72))

	s.execCapped(Action{Type: ActionPulse, Params: map[string]any{"intensity": 0.5}})

	for _, a := range rec.acts {
		if a.Type == ActionPulse {
			t.Fatal("a pulse reached the executor while stopping")
		}
	}
	if !s.Done() {
		t.Error("session not done after a pressure stop")
	}
}

func TestAPressureStopIsNotReportedAsASafeword(t *testing.T) {
	rec := &recExec{}
	s := NewSession("p3", "goal", nil, rec, "")
	sup := pinned(t, RungStopping, 72)
	sup.mu.Lock()
	sup.reason = "pressure 72.0 mmHg on channel 1, at or above the 70.0 mmHg stop threshold"
	sup.mu.Unlock()
	s.SetSupervisor(sup)

	s.execCapped(Action{Type: ActionPulse, Params: map[string]any{"intensity": 0.5}})

	w := s.LastWatch()
	if w.Safeword {
		t.Error("Safeword = true: the user did not say anything, the sensor did")
	}
	if !strings.Contains(w.Reason, "72") || !strings.Contains(w.Reason, "70") {
		t.Errorf("Reason = %q, want the reading and the threshold", w.Reason)
	}
}

func TestAPressureStopVentsThroughSafeState(t *testing.T) {
	rec := &recExec{}
	s := NewSession("p4", "goal", nil, rec, "")
	s.SetSupervisor(pinned(t, RungStopping, 72))

	s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.4}})

	var ended bool
	for _, a := range rec.acts {
		if a.Type == ActionEndSession {
			ended = true
		}
	}
	if !ended {
		t.Fatalf("no end_session action; executor saw %v", rec.acts)
	}
}

func TestAFailedVentOnAPressureStopTellsTheUserToCutPower(t *testing.T) {
	fe := &failExec{}
	s := NewSession("p5", "goal", nil, fe, "")
	s.SetSupervisor(pinned(t, RungStopping, 72))

	s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.4}})

	hist := s.History()
	if len(hist) == 0 {
		t.Fatal("no turn recorded for the stop")
	}
	last := hist[len(hist)-1].Text
	if !strings.Contains(last, "cut power at the switch") {
		t.Errorf("turn text = %q, want it to say to cut power", last)
	}
}

func TestProgressReportsTheRungAndTheReading(t *testing.T) {
	s := NewSession("p6", "goal", nil, &recExec{}, "")
	s.SetSupervisor(pinned(t, RungBackedOff, 63))

	p := s.Progress()
	if p.PressureRung != "backed_off" {
		t.Errorf("PressureRung = %q, want backed_off", p.PressureRung)
	}
	if p.PressureMmHg != 63 {
		t.Errorf("PressureMmHg = %v, want 63", p.PressureMmHg)
	}
}

func TestASessionWithNoSupervisorIsUnaffected(t *testing.T) {
	rec := &recExec{}
	s := NewSession("p7", "goal", nil, rec, "")
	// The ramp limiter is a separate mechanism from the one under test here;
	// leaving it on would clamp every first command to one step and mask
	// what this test measures. See TestIntensityCannotJumpStraightToFull.
	s.rampStep = 0
	// The silent default ceiling is another separate mechanism: with no
	// stated limit this session is held at DefaultIntensityLimit (0.60),
	// which would clamp the 0.80 below and mask what this test measures.
	// See TestCapAppliesTheSilentDefault for that behaviour on its own.
	s.SetUserLimit(1.0)
	// No SetSupervisor at all: dry-run, and every pre-existing test.
	res := s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.8}})

	if len(rec.acts) != 1 {
		t.Fatalf("executor saw %d actions, want 1", len(rec.acts))
	}
	if got := num(rec.acts[0].Params, "level"); got != 0.8 {
		t.Errorf("executed level = %v, want 0.8 unchanged", got)
	}
	if s.Done() {
		t.Error("session ended with no supervisor")
	}
	if res.Detail == "" {
		t.Error("expected the executor's own detail")
	}
	if p := s.Progress(); p.PressureRung != "" {
		t.Errorf("PressureRung = %q, want empty with no supervisor", p.PressureRung)
	}
}

// countingSup records how often the session asks for its rung.
type countingSup struct {
	*Supervisor
	calls int64
}

func (c *countingSup) Rung() Rung {
	atomic.AddInt64(&c.calls, 1)
	return c.Supervisor.Rung()
}

func TestSupervisorIsNotConsultedAfterTheSessionEnds(t *testing.T) {
	rec := &recExec{}
	s := NewSession("p8", "goal", nil, rec, "")
	s.SetSupervisor(pinned(t, RungStopping, 72))

	s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.4}})
	if !s.Done() {
		t.Fatal("precondition: session should be done")
	}
	before := len(rec.acts)

	// A second action after the session is over must not reach the hardware
	// and must not re-run the stop.
	s.execCapped(Action{Type: ActionPulse, Params: map[string]any{"intensity": 0.9}})
	if len(rec.acts) != before {
		t.Errorf("executor saw %d more actions after the session ended: %v", len(rec.acts)-before, rec.acts[before:])
	}
}

// The spec requires both halves: recovery returns usable power, AND repeated
// back-offs tighten a ceiling that never rises. A first back-off that caps
// the rest of the session at nearly zero satisfies the second and destroys
// the first — the scene is over in all but name.
func TestRecoveryFromOneBackOffRestoresUsablePower(t *testing.T) {
	rec := &recExec{}
	s := NewSession("r1", "goal", nil, rec, "")
	// The ramp limiter is a separate mechanism from the one under test here;
	// leaving it on would clamp every first command to one step and mask
	// what this test measures. See TestIntensityCannotJumpStraightToFull.
	s.rampStep = 0
	sup := pinned(t, RungBackedOff, 62)
	s.SetSupervisor(sup)

	// While backed off: zero.
	s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.8}})
	if got := num(rec.acts[len(rec.acts)-1].Params, "level"); got != 0 {
		t.Fatalf("while backed off level = %v, want 0", got)
	}

	// Pressure falls; the supervisor returns to watching.
	sup.mu.Lock()
	sup.rung = RungWatching
	sup.mu.Unlock()

	s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.8}})
	got := num(rec.acts[len(rec.acts)-1].Params, "level")
	if got < 0.5 {
		t.Fatalf("after recovery level = %v; one back-off must not leave the session effectively off", got)
	}
}

func TestEachBackOffTightensTheCeilingAndItNeverRises(t *testing.T) {
	rec := &recExec{}
	s := NewSession("r2", "goal", nil, rec, "")
	// The ramp limiter is a separate mechanism from the one under test here;
	// leaving it on would clamp every first command to one step and mask
	// what this test measures. See TestIntensityCannotJumpStraightToFull.
	s.rampStep = 0
	sup := pinned(t, RungWatching, 20)
	s.SetSupervisor(sup)

	levelAfterRecovery := func() float64 {
		sup.mu.Lock()
		sup.rung = RungBackedOff
		sup.mu.Unlock()
		s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 1.0}})

		sup.mu.Lock()
		sup.rung = RungWatching
		sup.mu.Unlock()
		s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 1.0}})
		return num(rec.acts[len(rec.acts)-1].Params, "level")
	}

	first := levelAfterRecovery()
	second := levelAfterRecovery()
	third := levelAfterRecovery()

	if !(first > second && second > third) {
		t.Fatalf("ceiling did not tighten across back-offs: %.3f, %.3f, %.3f", first, second, third)
	}
	if third >= 1.0 {
		t.Fatalf("third ceiling = %.3f, want well below full power", third)
	}
}

// Staying backed off across many actions is ONE back-off, not twenty: the
// ratchet counts entering the rung, not each action taken while in it.
func TestStayingBackedOffIsOneRatchetStep(t *testing.T) {
	rec := &recExec{}
	s := NewSession("r3", "goal", nil, rec, "")
	// The ramp limiter is a separate mechanism from the one under test here;
	// leaving it on would clamp every first command to one step and mask
	// what this test measures. See TestIntensityCannotJumpStraightToFull.
	s.rampStep = 0
	sup := pinned(t, RungBackedOff, 62)
	s.SetSupervisor(sup)

	for i := 0; i < 20; i++ {
		s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 1.0}})
	}
	sup.mu.Lock()
	sup.rung = RungWatching
	sup.mu.Unlock()
	s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 1.0}})

	got := num(rec.acts[len(rec.acts)-1].Params, "level")
	if got < 0.5 {
		t.Fatalf("after one sustained back-off level = %v; twenty actions were counted as twenty back-offs", got)
	}
}
