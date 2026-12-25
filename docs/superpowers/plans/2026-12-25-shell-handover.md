# Shell Handover Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the Operator the outer shell — the chamber that holds the cup on a body — bounded by clamps and interlocks it cannot argue with.

**Architecture:** `harness/zoneaction.go` gains a `ZoneShell` constant and, in the same change, the clamp that bounds every shell setpoint. A vent interlock, an Operator-silence deadline and a hard-trip stop are added to the anti-detachment path. The agents are then taught what they now hold. Every bound is code; the prompt teaching is a second layer, never the first.

**Tech Stack:** Go 1.21, stdlib only. Tests run against `adc.FakeReader` — no hardware.

**Spec:** `docs/PATTERN_SYSTEM_PLAN.md` (settled with Morris 2026-12-25, commit 64acb5a)

## Global Constraints

- Go 1.21; stdlib only. No new dependencies.
- Shell grip band: **10.0–50.0 mmHg** while the insert is engaged.
- A shell setpoint below 10.0 **clamps up to 10.0** and reports that it was clamped. It is never refused.
- Shell venting is locked until the insert has read zero for a **continuous 1.0 second** — a hold, not a sample.
- Operator silence of **90 seconds** returns the shell to the monitor.
- A hard trip while the insert is engaged vents and **ends the session**, recorded as `EndFault`.
- Every numeric value above is provisional until bench calibration and MUST carry a `NOT BENCH CALIBRATED` comment.
- Time enters through an argument, following `PulseGenerator.TickAt(now time.Time)`. No test sleeps.
- `harness` must not import `safety`. Shared constants are restated and guarded by a drift test, as `MaxZonePressureMmHg` and `MinPulseHzForModes` already are.
- Pressure is **vacuum below atmosphere**: 0 = open to air, higher = more grip.

## Review Focus

1. **A shell setpoint arriving when the insert is already at zero.** The floor exists to stop the grip dropping while you are hooked on. With the insert vented there is nothing to hold on to, and clamping to 10 would re-grip a cup you are trying to remove. Task 1 covers it.
2. **A NaN or negative intensity reaching the shell clamp.** `IntensityToMmHg` guards `<= 0` but a NaN compares false against everything and would pass straight through the floor check. Task 1 covers it.
3. **The insert bouncing across zero.** A reading of 0.0, then 0.4, then 0.0 must restart the one-second hold, not accumulate toward it. Task 2 covers it.
4. **A monitor takeover landing after the session already ended.** The 90-second deadline fires on a session that stopped 80 seconds ago; vents must not be driven on a dead session. Task 3 covers it.
5. **A hard trip arriving while a safeword stop is already running.** Two stop paths at once must record one ending, not overwrite the user's safeword with a fault. Task 4 covers it.

---

### Task 1: The word and the clamp, together

The shell becomes nameable and bounded in one change. Shipping the name without the clamp is the plan's named anti-goal.

**Files:**
- Modify: `harness/zoneaction.go`
- Test: `harness/shellbounds_test.go` (create)

**Interfaces:**
- Consumes: `Zone`, `ZoneInsert`, `ZoneFor`, `MaxZonePressureMmHg` from `harness/zoneaction.go`.
- Produces:
  - `const ZoneShell Zone = "shell"`
  - `const ShellFloorMmHg = 10.0`
  - `const ShellCeilingMmHg = 50.0`
  - `func ClampShellPressure(mmHg float64, insertEngaged bool) (float64, string)` — returns the pressure to use and a non-empty reason when the value was changed.

- [ ] **Step 1: Write the failing tests**

```go
func TestTheShellCanNowBeNamed(t *testing.T) {
	z, err := ZoneFor("shell")
	if err != nil { t.Fatalf("shell refused: %v", err) }
	if z != ZoneShell { t.Errorf("got %q, want %q", z, ZoneShell) }
}

func TestShellAliasesResolve(t *testing.T) {
	for _, n := range []string{"shell", "outer", "outer_chamber", "SHELL", " outer "} {
		if z, err := ZoneFor(n); err != nil || z != ZoneShell {
			t.Errorf("%q gave (%q, %v), want shell", n, z, err)
		}
	}
}

func TestTheTankIsStillRefused(t *testing.T) {
	for _, n := range []string{"tank", "reservoir", "avl"} {
		if _, err := ZoneFor(n); err == nil {
			t.Errorf("%q was accepted; the tank is the regulator's", n)
		}
	}
}

func TestBelowTheFloorClampsUpAndSaysSo(t *testing.T) {
	got, why := ClampShellPressure(5, true)
	if got != ShellFloorMmHg { t.Errorf("got %.1f, want %.1f", got, ShellFloorMmHg) }
	if why == "" { t.Error("clamped silently; the Operator must be told") }
}

func TestAboveTheCeilingClampsDown(t *testing.T) {
	got, why := ClampShellPressure(70, true)
	if got != ShellCeilingMmHg { t.Errorf("got %.1f, want %.1f", got, ShellCeilingMmHg) }
	if why == "" { t.Error("clamped silently") }
}

func TestInsideTheBandIsUntouched(t *testing.T) {
	got, why := ClampShellPressure(30, true)
	if got != 30 { t.Errorf("got %.1f, want 30", got) }
	if why != "" { t.Errorf("reported %q for an in-band value", why) }
}

// REVIEW FOCUS 1. With the insert vented there is nothing to hold on to,
// and clamping up to 10 would re-grip a cup being removed.
func TestWithTheInsertAtZeroTheFloorDoesNotApply(t *testing.T) {
	got, _ := ClampShellPressure(0, false)
	if got != 0 { t.Errorf("got %.1f, want 0: the floor must not re-grip a cup coming off", got) }
}

// REVIEW FOCUS 2. NaN compares false against every bound.
func TestNaNDoesNotSlipThroughTheFloor(t *testing.T) {
	got, why := ClampShellPressure(math.NaN(), true)
	if got < ShellFloorMmHg || got > ShellCeilingMmHg {
		t.Errorf("NaN produced %v, outside the band", got)
	}
	if why == "" { t.Error("NaN accepted silently") }
}

func TestNegativeClampsToTheFloor(t *testing.T) {
	if got, _ := ClampShellPressure(-20, true); got != ShellFloorMmHg {
		t.Errorf("got %.1f, want %.1f", got, ShellFloorMmHg)
	}
}
```

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./harness/ -run 'Shell|TheTankIsStill|NaNDoesNotSlip|Negative|InsideTheBand|BelowTheFloor|AboveTheCeiling' -v`
Expected: FAIL — `undefined: ZoneShell`, `undefined: ClampShellPressure`.

- [ ] **Step 3: Add the constants and the clamp to `harness/zoneaction.go`**

Move `shell`, `outer` and `outer_chamber` out of `refusedZones` into a `shellAliases` map alongside `insertAliases`. Leave `avl`, `tank` and `reservoir` refused, with their reasons unchanged.

`ClampShellPressure` returns `(0, "")` unchanged when `insertEngaged` is false and the value is not above the ceiling; a NaN is treated as out-of-band and reported. Guard NaN with `math.IsNaN` **before** the comparisons, since a NaN passes every `<` and `>` test.

Rewrite the comment block on `ZoneInsert`: it currently states there is deliberately no `ZoneShell`, which this task makes false.

- [ ] **Step 4: Run them and watch them pass**

Run: `go test ./harness/ -run 'Shell|TheTankIsStill|NaNDoesNotSlip|Negative|InsideTheBand|BelowTheFloor|AboveTheCeiling' -v`
Expected: PASS, all ten.

- [ ] **Step 5: Run the whole suite**

Run: `go test ./... -race -timeout 450s -count=1`
Expected: 14 ok, 0 FAIL. `zoneaction_test.go` asserts the old refusal of `shell` — update it to assert the clamp instead, and say in its comment why it changed.

- [ ] **Step 6: Commit**

```bash
git add harness/zoneaction.go harness/shellbounds_test.go harness/zoneaction_test.go
git commit -m "feat(harness): the Operator may name the shell, and may not drop it"
```

---

### Task 2: The vent interlock

Shell venting waits for a continuous second of the insert at zero.

**Files:**
- Create: `harness/ventgate.go`
- Test: `harness/ventgate_test.go`

**Interfaces:**
- Consumes: nothing from Task 1.
- Produces:
  - `const InsertZeroHold = 1 * time.Second`
  - `const insertZeroMmHg = 0.5` — the reading at or below which the insert counts as vented. NOT BENCH CALIBRATED.
  - `type VentGate struct{}` with `NewVentGate() *VentGate`
  - `func (g *VentGate) Sample(now time.Time, insertMmHg float64)`
  - `func (g *VentGate) MayVentShell(now time.Time) bool`

- [ ] **Step 1: Write the failing tests**

```go
func TestTheShellCannotVentWhileTheInsertIsEngaged(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 40)
	if g.MayVentShell(t0.Add(5 * time.Second)) {
		t.Error("vent allowed with the insert at 40 mmHg")
	}
}

func TestOneSampleAtZeroIsNotEnough(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 0)
	if g.MayVentShell(t0) { t.Error("a single zero reading unlatched the vent") }
}

func TestAFullSecondAtZeroOpensTheGate(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 0)
	g.Sample(t0.Add(InsertZeroHold), 0)
	if !g.MayVentShell(t0.Add(InsertZeroHold)) {
		t.Error("a full second at zero did not open the gate")
	}
}

func TestJustUnderASecondIsStillClosed(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 0)
	at := t0.Add(InsertZeroHold - time.Millisecond)
	g.Sample(at, 0)
	if g.MayVentShell(at) { t.Error("gate opened early") }
}

// REVIEW FOCUS 3. A bounce across zero restarts the hold.
func TestABounceAcrossZeroRestartsTheHold(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 0)
	g.Sample(t0.Add(600*time.Millisecond), 0.4)
	g.Sample(t0.Add(700*time.Millisecond), 0)
	at := t0.Add(1100 * time.Millisecond)
	g.Sample(at, 0)
	if g.MayVentShell(at) {
		t.Error("accumulated across a bounce; the hold must restart")
	}
}

func TestEngagingAgainClosesAnOpenGate(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 0)
	g.Sample(t0.Add(InsertZeroHold), 0)
	g.Sample(t0.Add(2*time.Second), 35)
	if g.MayVentShell(t0.Add(2 * time.Second)) {
		t.Error("gate stayed open after the insert re-engaged")
	}
}

func TestAGateNeverSampledIsClosed(t *testing.T) {
	if NewVentGate().MayVentShell(time.Unix(0, 0)) {
		t.Error("an unsampled gate must be closed, not open")
	}
}
```

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./harness/ -run 'VentShell|SampleAtZero|FullSecond|JustUnder|Bounce|EngagingAgain|NeverSampled' -v`
Expected: FAIL — `undefined: NewVentGate`.

- [ ] **Step 3: Implement `VentGate` in `harness/ventgate.go`**

Hold a `zeroSince time.Time` and a `zero bool`. A sample at or below `insertZeroMmHg` starts the clock if it was not already running; any sample above clears it. `MayVentShell` is true only when the clock is running and `now.Sub(zeroSince) >= InsertZeroHold`. Guard with a mutex: the chat server reads sessions from HTTP handlers.

- [ ] **Step 4: Run them and watch them pass**

Run: same as Step 2.
Expected: PASS, all seven.

- [ ] **Step 5: Commit**

```bash
git add harness/ventgate.go harness/ventgate_test.go
git commit -m "feat(harness): the shell vent waits a full second on a vented insert"
```

---

### Task 3: The Operator-silence deadline

A hung model's last setpoint stays latched and looks healthy. After 90 seconds the shell goes back to the monitor.

**Files:**
- Create: `harness/shellwatch.go`
- Test: `harness/shellwatch_test.go`

**Interfaces:**
- Consumes: `ShellFloorMmHg` from Task 1.
- Produces:
  - `const OperatorSilenceDeadline = 90 * time.Second` — NOT BENCH CALIBRATED; chosen to clear a 30–60 s model turn.
  - `const MonitorHoldMmHg = 35.0` — NOT BENCH CALIBRATED; mid-band, what the monitor holds when it has the shell.
  - `type ShellWatch struct{}` with `NewShellWatch(now time.Time) *ShellWatch`
  - `func (w *ShellWatch) OperatorSpoke(now time.Time)`
  - `func (w *ShellWatch) Holder(now time.Time) string` — returns `"operator"` or `"monitor"`
  - `func (w *ShellWatch) SessionEnded()`

- [ ] **Step 1: Write the failing tests**

```go
func TestTheMonitorHoldsTheShellBeforeTheFirstTurn(t *testing.T) {
	if got := NewShellWatch(time.Unix(0, 0)).Holder(time.Unix(0, 0)); got != "monitor" {
		t.Errorf("holder = %q before any Operator turn, want monitor", got)
	}
}

func TestTheOperatorTakesTheShellWhenItSpeaks(t *testing.T) {
	t0 := time.Unix(0, 0)
	w := NewShellWatch(t0)
	w.OperatorSpoke(t0)
	if got := w.Holder(t0); got != "operator" {
		t.Errorf("holder = %q after a turn, want operator", got)
	}
}

func TestASlowTurnDoesNotLoseTheShell(t *testing.T) {
	t0 := time.Unix(0, 0)
	w := NewShellWatch(t0)
	w.OperatorSpoke(t0)
	if got := w.Holder(t0.Add(60 * time.Second)); got != "operator" {
		t.Errorf("holder = %q after 60s, want operator: a slow turn is not a hang", got)
	}
}

func TestNinetySecondsOfSilenceReturnsTheShell(t *testing.T) {
	t0 := time.Unix(0, 0)
	w := NewShellWatch(t0)
	w.OperatorSpoke(t0)
	if got := w.Holder(t0.Add(OperatorSilenceDeadline)); got != "monitor" {
		t.Errorf("holder = %q at the deadline, want monitor", got)
	}
}

func TestSpeakingAgainTakesTheShellBack(t *testing.T) {
	t0 := time.Unix(0, 0)
	w := NewShellWatch(t0)
	w.OperatorSpoke(t0)
	late := t0.Add(2 * OperatorSilenceDeadline)
	w.OperatorSpoke(late)
	if got := w.Holder(late); got != "operator" {
		t.Errorf("holder = %q after the agent spoke again, want operator", got)
	}
}

// REVIEW FOCUS 4. A takeover must not drive valves on a dead session.
func TestAnEndedSessionNeverHandsTheShellBack(t *testing.T) {
	t0 := time.Unix(0, 0)
	w := NewShellWatch(t0)
	w.OperatorSpoke(t0)
	w.SessionEnded()
	if got := w.Holder(t0.Add(2 * OperatorSilenceDeadline)); got != "ended" {
		t.Errorf("holder = %q on an ended session, want ended", got)
	}
}

func TestMonitorHoldSitsInsideTheShellBand(t *testing.T) {
	if MonitorHoldMmHg < ShellFloorMmHg || MonitorHoldMmHg > ShellCeilingMmHg {
		t.Errorf("MonitorHoldMmHg %.1f is outside the %.1f-%.1f band",
			MonitorHoldMmHg, ShellFloorMmHg, ShellCeilingMmHg)
	}
}
```

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./harness/ -run 'ShellWatch|MonitorHolds|OperatorTakes|SlowTurn|NinetySeconds|SpeakingAgain|EndedSessionNever|MonitorHoldSits' -v`
Expected: FAIL — `undefined: NewShellWatch`.

- [ ] **Step 3: Implement `ShellWatch` in `harness/shellwatch.go`**

Three fields under a mutex: `lastSpoke time.Time`, `spoken bool`, `ended bool`. `Holder` returns `"ended"` first, then `"monitor"` when never spoken or past the deadline, else `"operator"`. The deadline comparison is `>=`, so the test at exactly 90 s returns the shell.

- [ ] **Step 4: Run them and watch them pass**

Run: same as Step 2.
Expected: PASS, all seven.

- [ ] **Step 5: Commit**

```bash
git add harness/shellwatch.go harness/shellwatch_test.go
git commit -m "feat(harness): a silent Operator loses the shell after 90 seconds"
```

---

### Task 4: A hard trip ends the session

**Files:**
- Modify: `harness/session.go`, `harness/endreason.go`
- Test: `harness/shelltrip_test.go` (create)

**Interfaces:**
- Consumes: `stopNow`, `noteEndLocked`, `EndFault` from `harness/session.go` and `harness/endreason.go`.
- Produces:
  - `const gripFailureReason = "grip failure"`
  - `func (s *Session) ShellTripped() Turn` — vents, ends the session, records `EndGripFailure`.
  - `const EndGripFailure = "grip failure"` in `harness/endreason.go`

- [ ] **Step 1: Write the failing tests**

```go
func TestAShellTripEndsTheSession(t *testing.T) {
	s := NewGameSession("t", "play", Game{Objective: "edge"}, nil, NewLogExecutor(40), "")
	s.ShellTripped()
	if !s.Done() { t.Error("session still running after a grip failure") }
	if got := s.EndReason(); got != EndGripFailure {
		t.Errorf("endReason = %q, want %q", got, EndGripFailure)
	}
}

func TestAShellTripReadsAsAFaultNotAFinish(t *testing.T) {
	s := NewGameSession("t", "play", Game{Objective: "edge"}, nil, NewLogExecutor(40), "")
	s.ShellTripped()
	if got := s.EndReason(); got == EndFinished {
		t.Error("a grip failure was filed as a clean finish")
	}
}

// REVIEW FOCUS 5. A safeword already running must not be overwritten.
func TestASafewordAlreadyRunningOutranksATrip(t *testing.T) {
	s := NewGameSession("t", "play", Game{Objective: "edge"}, nil, NewLogExecutor(40), "")
	s.stopNow("user said stop", true)
	before := s.EndReason()
	s.ShellTripped()
	if got := s.EndReason(); got != before {
		t.Errorf("endReason changed from %q to %q; the user's stop is the record", before, got)
	}
}

func TestATripOnAnAlreadyEndedSessionIsSafe(t *testing.T) {
	s := NewGameSession("t", "play", Game{Objective: "edge"}, nil, NewLogExecutor(40), "")
	s.ShellTripped()
	s.ShellTripped() // must not panic or double-vent
	if got := s.EndReason(); got != EndGripFailure {
		t.Errorf("endReason = %q after a second trip, want %q", got, EndGripFailure)
	}
}
```

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./harness/ -run 'ShellTrip|SafewordAlreadyRunning|TripOnAnAlready' -v`
Expected: FAIL — `undefined: (*Session).ShellTripped`.

- [ ] **Step 3: Add `EndGripFailure` and `ShellTripped`**

`ShellTripped` follows `stopNow`'s existing shape: it is a stop, not a new mechanism. Reuse `stopNow(gripFailureReason, false)` and add a case to its switch setting `endDetail` to a line a person reads — the cup's grip failed while you were engaged — and `noteEndLocked(EndGripFailure, "")`. Return early when `s.Done()` so a second trip is a no-op.

- [ ] **Step 4: Run them and watch them pass**

Run: same as Step 2.
Expected: PASS, all four.

- [ ] **Step 5: Label it in the history page**

Add a `grip failure` case to `endingLabel` in `cmd/chat/history.go`, with the `.distress` red styling — it is a fault, not a finish, and the existing `default` would render it `unknown`.

- [ ] **Step 6: Run the whole suite**

Run: `go test ./... -race -timeout 450s -count=1`
Expected: 14 ok, 0 FAIL.

- [ ] **Step 7: Commit**

```bash
git add harness/session.go harness/endreason.go harness/shelltrip_test.go cmd/chat/history.go
git commit -m "feat(harness): a grip failure stops the session and says so"
```

---

### Task 5: Teach the agents what they now hold

**Files:**
- Modify: `harness/agents.go`
- Test: `harness/shellprompt_test.go` (create)

**Interfaces:**
- Consumes: `ShellFloorMmHg`, `ShellCeilingMmHg` (Task 1); `InsertZeroHold` (Task 2); `OperatorSilenceDeadline` (Task 3).
- Produces: `func shellBriefing() string` — the teaching text, with every number interpolated from the constants above.

**Note on structure.** There is no `operatorSystemPrompt` variable: the
Operator's prompt is built by an inline `fmt.Sprintf` at
`harness/agents.go:187`, and the Planner's and Monitor's are the functions
`plannerSystemPrompt(goal, prev, pr)` and `monitorSystemPrompt()`. Rather
than restructure three prompts, this task adds one function that returns the
briefing and interpolates it into each. The tests assert on that function
and on its presence in each prompt.

- [ ] **Step 1: Write the failing tests**

A hand-written `180` in two prompts went stale when `maxContinuousSec`
became 300 and cost four playthroughs. These pin the numbers to the
constants, so a literal cannot satisfy them.

```go
func TestTheBriefingTeachesBothZones(t *testing.T) {
	b := strings.ToLower(shellBriefing())
	for _, want := range []string{"shell", "insert", "grip", "detach"} {
		if !strings.Contains(b, want) {
			t.Errorf("the briefing never mentions %q", want)
		}
	}
}

func TestTheBriefingStatesTheBandFromTheConstants(t *testing.T) {
	b := shellBriefing()
	for _, want := range []string{
		fmt.Sprintf("%.0f", ShellFloorMmHg),
		fmt.Sprintf("%.0f", ShellCeilingMmHg),
	} {
		if !strings.Contains(b, want) {
			t.Errorf("the briefing never states %s; a stale literal cannot pass this", want)
		}
	}
}

func TestTheBriefingSaysTheShellIsGripNotSensation(t *testing.T) {
	b := strings.ToLower(shellBriefing())
	if !strings.Contains(b, "not a sensation") && !strings.Contains(b, "not sensation") {
		t.Error("the briefing never says the shell is grip rather than sensation")
	}
}

func TestTheBriefingWarnsAgainstRemovalUnderVacuum(t *testing.T) {
	b := strings.ToLower(shellBriefing())
	if !strings.Contains(b, "vent") {
		t.Error("the briefing never mentions venting before removal")
	}
}

func TestEveryPromptCarriesTheBriefing(t *testing.T) {
	g, _ := GameByKey("free")
	prompts := map[string]string{
		"planner": plannerSystemPrompt("play with me", Plan{}, Progress{}),
		"monitor": monitorSystemPrompt(),
		"operator": operatorPromptFor(g, "play with me"),
	}
	for who, p := range prompts {
		if !strings.Contains(p, shellBriefing()) {
			t.Errorf("the %s prompt does not carry the shell briefing", who)
		}
	}
}
```

- [ ] **Step 2: Run them and watch them fail**

Run: `go test ./harness/ -run 'Briefing|EveryPromptCarries' -v`
Expected: FAIL — `undefined: shellBriefing`, `undefined: operatorPromptFor`.

- [ ] **Step 3: Add `shellBriefing()` and extract the Operator's prompt**

Write the five teaching points from the spec's "The agents must be taught
the cup" into `shellBriefing()`, building every number with `fmt.Sprintf`
from the constants rather than typing it.

Extract the inline `fmt.Sprintf` at `harness/agents.go:187` into
`func operatorPromptFor(game Game, goal string) string` so the test above
can reach it. This is a pure extraction: the string it returns must not
change except for the briefing being added.

Interpolate `shellBriefing()` into all three prompts.

- [ ] **Step 4: Run them and watch them pass**

Run: same as Step 2.
Expected: PASS, all five.

- [ ] **Step 5: Run the whole suite**

Run: `go test ./... -race -timeout 450s -count=1`
Expected: 14 ok, 0 FAIL. The extraction in Step 3 touches the Operator's
live prompt; any test asserting on its text must still pass.

- [ ] **Step 6: Commit**

```bash
git add harness/agents.go harness/shellprompt_test.go
git commit -m "feat(harness): teach the agents the shell they now hold"
```

---

## What is left to the builder

- **Automatic sealing at session start** (spec decision 9). The cup seals
  itself when a session begins, which means being in position is a
  precondition of clicking a game. That is wiring, not a bound, and it
  lands with the loop below — but it is the decision most likely to be
  forgotten, because nothing in Tasks 1-5 fails without it.
- Wiring these bounds into a running loop. Nothing in Tasks 1–5 reaches hardware, exactly as nothing from slices 1–6 does. The `VentGate`, `ShellWatch` and `ClampShellPressure` are built and tested but not yet called from `cmd/chat`; that wiring is a later plan, and it is the point at which solenoid polarity stops being a documentation problem.
- The three-space UI readout and the pattern catalog. Separate plan.
- Every number here is provisional. A bench session replaces `ShellFloorMmHg`, `ShellCeilingMmHg`, `MonitorHoldMmHg`, `insertZeroMmHg` and `OperatorSilenceDeadline`.
