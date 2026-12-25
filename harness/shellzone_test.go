package harness

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func shellSession() *Session {
	s := &Session{ID: "t", persona: "p", Goal: "g", exec: NewLogExecutor(80)}
	s.pressureCeiling = 0.25 // a tight SENSATION cap
	return s
}

func shellAct(level float64) Action {
	return Action{Type: ActionSetIntensity, Params: map[string]any{"level": level, "zone": "shell"}}
}

// THE SENSATION CAP MUST NEVER REACH THE GRIP.
//
// The cap chain answers "how hard should this feel". The shell answers
// "does the cup stay on her body". Riding the same clamp, a user saying
// "never above 0.25" would silently cut the grip to 17.5 mmHg — asking for
// gentler would make the cup more likely to come off. The shell gets
// ClampShellPressure and nothing else.
func TestTheSensationCapDoesNotThrottleTheShell(t *testing.T) {
	s := shellSession()
	s.insertLevel = 0.5                // engaged, so the floor is live
	res := s.execCapped(shellAct(0.5)) // 35 mmHg, well above the 0.25 cap
	if !res.OK {
		t.Fatalf("a shell command inside its band failed: %s", res.Detail)
	}
	if strings.Contains(res.Detail, "capped") {
		t.Errorf("the shell was put through the sensation cap: %s", res.Detail)
	}
	if got := num(res.Action.Params, "mmHg"); got != 35 {
		t.Errorf("shell pressure = %.1f mmHg, want 35: the sensation cap clipped the grip", got)
	}
}

// AND NEITHER MUST THE RAMP LIMITER.
//
// The ramp bounds how FAST sensation may climb. Applied to the shell it
// would rate-limit the grip that holds the cup on — it could not grab
// quickly, and could not recover grip after a slip.
func TestTheRampDoesNotRateLimitTheGrip(t *testing.T) {
	s := shellSession()
	s.insertLevel = 0.5
	// Straight to the top of the band from cold. A ramp would shave this.
	res := s.execCapped(shellAct(MmHgToIntensity(ShellCeilingMmHg)))
	if got := num(res.Action.Params, "mmHg"); got != ShellCeilingMmHg {
		t.Errorf("shell pressure = %.1f mmHg, want %.1f: the ramp limiter throttled the grip",
			got, ShellCeilingMmHg)
	}
}

// THE SHELL IS STILL BOUNDED — by its own band.
func TestTheShellIsClampedToItsCeiling(t *testing.T) {
	s := shellSession()
	s.insertLevel = 0.5
	res := s.execCapped(shellAct(1.0)) // 70 mmHg, above the 50 ceiling
	if got := num(res.Action.Params, "mmHg"); got != ShellCeilingMmHg {
		t.Errorf("shell pressure = %.1f mmHg, want the ceiling %.1f", got, ShellCeilingMmHg)
	}
	if !strings.Contains(res.Detail, "clamped down to its ceiling") {
		t.Errorf("the Operator is not told its shell request was clamped: %s", res.Detail)
	}
}

// THE FLOOR HOLDS WHILE A BODY IS HOOKED ON THE INSERT.
func TestTheShellFloorHoldsWhileTheInsertIsEngaged(t *testing.T) {
	s := shellSession()
	s.insertLevel = 0.5
	res := s.execCapped(shellAct(0.01)) // 0.7 mmHg: effectively vented
	if got := num(res.Action.Params, "mmHg"); got != ShellFloorMmHg {
		t.Errorf("shell pressure = %.1f mmHg, want the floor %.1f: the cup could detach",
			got, ShellFloorMmHg)
	}
	if !strings.Contains(res.Detail, "holds the cup on") {
		t.Errorf("the Operator is not told why it was clamped up: %s", res.Detail)
	}
}

// AND LETS GO WHEN THE INSERT IS VENTED, so the cup can be taken off.
func TestTheShellFloorLiftsOnceTheInsertIsVented(t *testing.T) {
	s := shellSession()
	s.insertLevel = 0 // nothing hooked on
	res := s.execCapped(shellAct(0))
	if got := num(res.Action.Params, "mmHg"); got != 0 {
		t.Errorf("shell pressure = %.1f mmHg, want 0: the floor re-gripped a cup being removed", got)
	}
}

// THE INSERT PATH IS UNCHANGED. The sensation cap still binds it.
func TestTheInsertStillGoesThroughTheSensationCap(t *testing.T) {
	s := shellSession() // cap 0.25
	res := s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.9}})
	if !strings.Contains(res.Detail, "capped") {
		t.Errorf("an uncapped insert command got through: %s", res.Detail)
	}
	if got := num(res.Action.Params, "level"); got != 0.25 {
		t.Errorf("insert level = %.2f, want the cap 0.25", got)
	}
}

// A ZONE IT MAY NOT DRIVE IS AN ERROR IT READS, not a silent remap.
func TestARefusedZoneFailsLoudly(t *testing.T) {
	for _, z := range []string{"tank", "avl", "nonsense"} {
		s := shellSession()
		res := s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.3, "zone": z}})
		if res.OK {
			t.Errorf("zone %q was accepted", z)
		}
		if res.Detail == "" {
			t.Errorf("zone %q was refused with no reason the Operator can read", z)
		}
	}
}

// THE DRY RUN NAMES THE CHAMBER. A shell command that logs as a plain
// intensity is indistinguishable from an insert one in the transcript —
// which is how four fabricated "shell locked at 35 mmHg" lines went
// unnoticed.
func TestTheDryRunNamesTheShell(t *testing.T) {
	s := shellSession()
	s.insertLevel = 0.5
	res := s.execCapped(shellAct(0.5))
	if !strings.Contains(res.Detail, "shell") {
		t.Errorf("the dry-run line does not name the shell: %s", res.Detail)
	}
	if !strings.Contains(res.Detail, "mmHg") {
		t.Errorf("the dry-run line does not give the shell pressure: %s", res.Detail)
	}
}

// THE VENT GATE IS FED. A gate nothing samples can never answer honestly;
// VentGate.Sample had no production caller at all.
func TestTheVentGateIsSampledFromInsertCommands(t *testing.T) {
	s := shellSession()
	s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.2}})
	if s.ventGate == nil {
		t.Fatal("an insert command did not feed the vent gate; VentGate.Sample still has no caller")
	}
	if s.ventGate.MayVentShell(time.Now()) {
		t.Error("the gate permits a shell vent while the insert is under pressure")
	}
	// And it opens once the insert has read zero long enough.
	s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0}})
	if s.ventGate.MayVentShell(time.Now().Add(InsertZeroHold + time.Second)) {
		return
	}
	t.Error("the gate never opens, even with the insert at zero past the hold")
}

// ON REAL HARDWARE THE SHELL MUST REFUSE, LOUDLY, UNTIL IT CAN REGULATE.
//
// The machine has SetOuterVacuumValve and SetOuterVentValve — valves, not a
// setpoint. Driving the shell TO a pressure needs a regulator loop that does
// not exist and cannot be written without a bench. Routing a shell command
// to SetIntensity would drive the INSERT, and quietly accepting it would
// rebuild exactly the trap set_pattern was: a verb the Operator believes
// worked, narrating a grip that is not there, on the one subsystem whose
// job is keeping the cup attached to a body.
//
// Dry-run simulates it honestly. Live refuses and says why.
func TestTheShellRefusesOnLiveHardwareRatherThanDrivingTheInsert(t *testing.T) {
	src := readHarnessSource(t, "executor_hw.go")
	if !strings.Contains(src, "ZoneShell") {
		t.Fatal("the hardware executor does not check the zone, so a shell command drives the insert")
	}
	for _, want := range []string{"no shell regulator", "ErrNotImplemented"} {
		if !strings.Contains(src, want) {
			t.Errorf("the hardware executor does not refuse the shell with %q", want)
		}
	}
}

func readHarnessSource(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

// THE OPERATOR MUST BE TOLD IT CAN NOW DRIVE THE SHELL, and told the three
// things about it that are not true of the insert.
func TestTheOperatorIsTaughtTheShellZone(t *testing.T) {
	s := shellSession()
	got := flatten(s.systemPrompt())
	for _, want := range []string{
		`"zone": "insert" (default) or "shell"`,
		"THE SHELL IS YOURS TO DRIVE",
		"Your sensation ceiling does NOT apply to the shell",
		"YOU CANNOT DROP THE GRIP WHILE THE INSERT IS ENGAGED",
		"SAY NOTHING ABOUT THE SHELL YOU DID NOT SEND",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the Operator prompt is missing %q", want)
		}
	}
	// The band, from the constants, never typed.
	if !strings.Contains(got, fmt.Sprintf("%.0f to %.0f mmHg", ShellFloorMmHg, ShellCeilingMmHg)) {
		t.Error("the prompt does not state the grip band from its constants")
	}
	if !strings.Contains(got, fmt.Sprintf("%.0f mm undercut", InsertUndercutMm)) {
		t.Error("the prompt does not say why the floor exists")
	}
}

// AND THE UNDERCUT FIGURE HAS ONE SOURCE. It was written out in three
// places; a prompt that drifts from the clamp's own reason is a prompt that
// teaches the wrong thing about why the grip cannot be dropped.
func TestTheUndercutIsNotHardcodedInTheProse(t *testing.T) {
	for _, f := range []string{"shellbriefing.go", "modes.go", "zoneaction.go"} {
		src := readHarnessSource(t, f)
		if strings.Contains(src, "4 mm undercut") && !strings.Contains(src, "InsertUndercutMm") {
			t.Errorf("%s spells the undercut out without reference to InsertUndercutMm", f)
		}
	}
}
