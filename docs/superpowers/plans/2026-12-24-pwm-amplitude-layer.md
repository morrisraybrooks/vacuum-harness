# PWM Amplitude Layer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make `harness.Machine.SetIntensity` drive real pump duty on hardware PWM, so an intensity the agents negotiate becomes actual vacuum.

**Architecture:** A new `gpio.PWMLine` primitive with a sysfs implementation and a fake, mirroring the existing `gpiocdev.go` / `fake.go` split. Pin 18 leaves the actuator's GPIO claim list and becomes a PWM channel; `SetPumpDuty` carries the L293D enable pin with it. `cmd/estop` claims the channel too and zeroes it on latch.

**Tech Stack:** Go 1.21, stdlib only. `/sys/class/pwm` for hardware PWM. No new dependencies.

**Spec:** `docs/superpowers/specs/2026-12-24-pwm-amplitude-layer-design.md`

## Global Constraints

- Go 1.21, stdlib only; no new dependencies.
- Scope is **pump only**. `Tens`, `SetPattern` and `Speak` keep returning
  `harness.ErrNotImplemented`. The dedicated pulser pin (15) stays dark.
- Duty is `0..1`, clamped. Linear to `0..100%` of period, no stall floor
  until a real pump says otherwise.
- **Enable-low is the authoritative cut-off, duty-zero is best-effort
  reinforcement.** No test or code may invert that priority.
- Ordering is asymmetric — energize last, de-energize first:
  raising is duty **then** enable High; dropping to 0 is enable Low
  **then** duty 0.
- `SetPumpDuty` is the only method in `hardware/actuator` permitted to
  drive `PinPumpEnable` High. Nothing else may.
- A missing `pwmchip` directory must make `Open()` fail so the process
  falls back to dry-run. Never a half-live machine.
- Requires `dtoverlay=pwm`. Pi-only; the ODROID ARM64 target does not get
  this layer.

## Review Focus

Failure modes the design implies that no obvious task would otherwise test:

1. **A vent landing mid-`Pulse` must not be undone by the restore.** `Pulse` sleeps, then writes the old duty back; an estop latch or `ActionEndSession` during that sleep would otherwise re-energize the pump after a safe state. Task 5.
2. **`Pulse` must not block a vent.** If the sleep is held inside the actuator's mutex, a safeword's `SafeState` waits out the whole pulse. Task 5.
3. **A failed duty write must not report a failed vent.** Enable-low is the real cut; an unreachable sysfs file must not be what decides the vent failed. Task 3.
4. **`SetPumpDuty(0)` must leave enable Low, not just duty 0.** Otherwise the pump sits enabled at zero duty, one stray write from running. Task 2.
5. **Clamping must cover NaN and ±Inf,** not just out-of-range floats — `num(a.Params, "level")` parses agent-supplied JSON, so a model can emit anything. Task 1.

---

### Task 1: `gpio.PWMLine` and `FakePWM`

**Files:**
- Modify: `hardware/gpio/gpio.go` (add the interface)
- Create: `hardware/gpio/fakepwm.go`
- Test: `hardware/gpio/fakepwm_test.go`

**Interfaces:**
- Produces:
```go
type PWMLine interface {
	SetDuty(fraction float64) error
	Duty() float64
	Close() error
}
func NewFakePWM() *FakePWM
```
  `FakePWM` additionally exposes `SetDutyErr(error)` so later tasks can force
  a write failure, and `Closed() bool`.

- [x] **Step 1: Write the failing tests**

```go
func TestFakePWMClampsRange(t *testing.T) {
	for _, tc := range []struct{ in, want float64 }{
		{-1, 0}, {0, 0}, {0.5, 0.5}, {1, 1}, {2, 1},
		{math.NaN(), 0}, {math.Inf(1), 1}, {math.Inf(-1), 0},
	} {
		p := gpio.NewFakePWM()
		if err := p.SetDuty(tc.in); err != nil { t.Fatal(err) }
		if got := p.Duty(); got != tc.want {
			t.Fatalf("SetDuty(%v) duty = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestFakePWMCloseZeroesDuty(t *testing.T) {
	p := gpio.NewFakePWM()
	_ = p.SetDuty(0.8)
	if err := p.Close(); err != nil { t.Fatal(err) }
	if p.Duty() != 0 { t.Fatalf("duty after Close = %v, want 0", p.Duty()) }
	if !p.Closed() { t.Fatal("Closed() = false after Close") }
}

func TestFakePWMSetDutyAfterCloseErrors(t *testing.T) {
	p := gpio.NewFakePWM()
	_ = p.Close()
	if err := p.SetDuty(0.5); err == nil {
		t.Fatal("SetDuty after Close = nil, want error")
	}
}

func TestFakePWMForcedError(t *testing.T) {
	p := gpio.NewFakePWM()
	p.SetDutyErr(errors.New("boom"))
	if err := p.SetDuty(0.5); err == nil { t.Fatal("want forced error") }
	if p.Duty() != 0 { t.Fatalf("duty = %v after failed write, want 0", p.Duty()) }
}
```

Covers Review Focus 5.

- [x] **Step 2: Run to verify they fail**

Run: `go test ./hardware/gpio/ -run TestFakePWM -v`
Expected: FAIL — `undefined: gpio.NewFakePWM`.

- [x] **Step 3: Implement `PWMLine` in `gpio.go` and `FakePWM` in `fakepwm.go`**

Clamp with an explicit NaN check (`f != f` or `math.IsNaN`) before the range
clamp — NaN compares false against both bounds, so a bare min/max leaves it
through. Mutex-guarded, as `fake.go` does.

- [x] **Step 4: Run to verify they pass**

Run: `go test ./hardware/gpio/ -run TestFakePWM -v -race`
Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add hardware/gpio/gpio.go hardware/gpio/fakepwm.go hardware/gpio/fakepwm_test.go
git commit -m "feat(gpio): PWMLine primitive and a fake to test it without pins"
```

---

### Task 2: `actuator.SetPumpDuty`, with the enable pin

**Files:**
- Modify: `hardware/actuator/actuator.go` (`outputPins`, `Actuator`, `New`, new method)
- Test: `hardware/actuator/pump_test.go` (create)

**Interfaces:**
- Consumes: `gpio.PWMLine`, `gpio.NewFakePWM` from Task 1.
- Produces:
```go
func NewWithPump(chip gpio.Chip, pump gpio.PWMLine) (*Actuator, error)
func (a *Actuator) SetPumpDuty(fraction float64) error
func (a *Actuator) PumpDuty() float64
```
  `New(chip)` stays, as `NewWithPump(chip, nil)`. `SetPumpDuty` errors when
  `pump` is nil.

- [x] **Step 1: Write the failing tests**

```go
func TestSetPumpDutyRaisesEnableAfterDuty(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	a, err := actuator.NewWithPump(c, p)
	if err != nil { t.Fatal(err) }
	if err := a.SetPumpDuty(0.7); err != nil { t.Fatal(err) }
	if p.Duty() != 0.7 { t.Fatalf("duty = %v, want 0.7", p.Duty()) }
	if c.State(actuator.PinPumpEnable) != gpio.High {
		t.Fatal("enable not High after SetPumpDuty(0.7)")
	}
}

func TestSetPumpDutyZeroDropsEnable(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	a, _ := actuator.NewWithPump(c, p)
	_ = a.SetPumpDuty(0.7)
	if err := a.SetPumpDuty(0); err != nil { t.Fatal(err) }
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Fatal("enable still High after SetPumpDuty(0)")
	}
	if p.Duty() != 0 { t.Fatalf("duty = %v, want 0", p.Duty()) }
}

func TestSetPumpDutyNoPWMLineErrors(t *testing.T) {
	a, _ := actuator.New(gpio.NewFakeChip())
	if err := a.SetPumpDuty(0.5); err == nil {
		t.Fatal("SetPumpDuty with no PWM line = nil, want error")
	}
}

func TestOutputPinsNoLongerClaimsPumpPWM(t *testing.T) {
	for _, p := range actuator.OutputPins() {
		if p == actuator.PinPumpPWM {
			t.Fatal("OutputPins() still contains PinPumpPWM; it belongs to the PWM peripheral")
		}
	}
}

func TestEnableStaysLowWhenDutyWriteFails(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	a, _ := actuator.NewWithPump(c, p)
	p.SetDutyErr(errors.New("sysfs gone"))
	if err := a.SetPumpDuty(0.7); err == nil { t.Fatal("want error") }
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Fatal("enable raised despite failed duty write")
	}
}
```

Covers Review Focus 4, and pins the duty-then-enable ordering by proving
enable stays Low when the duty write fails.

- [x] **Step 2: Run to verify they fail**

Run: `go test ./hardware/actuator/ -run 'TestSetPumpDuty|TestOutputPins|TestEnableStays' -v`
Expected: FAIL — `undefined: actuator.NewWithPump`.

- [x] **Step 3: Implement**

Remove `PinPumpPWM` from `outputPins`; keep the constant, documented as owned
by the PWM peripheral. Add the `pump gpio.PWMLine` field. `SetPumpDuty`:
on `fraction > 0`, write duty, return the error without touching enable if it
fails, then drive enable High; on `fraction == 0`, drive enable Low first,
then write duty 0, joining both errors.

- [x] **Step 4: Run to verify they pass**

Run: `go test ./hardware/actuator/ -v -race`
Expected: PASS, including the pre-existing vent tests.

- [x] **Step 5: Update the two existing pin-18 assertions**

`actuator_test.go:44` asserts `PUMP_PWM` is driven Low by the vent, and the
`OutputPins()` loop at `:161` claims every listed pin. Pin 18 is no longer a
GPIO line, so both must change — **replaced, not deleted**: the duty-zero
assertion in Task 3 takes over what `:44` protected. The pulser-before-pump
ordering check at `:85` stays as it is.

- [x] **Step 6: Commit**

```bash
git add hardware/actuator/
git commit -m "feat(actuator): SetPumpDuty drives duty and the L293D enable pin

Pin 18 leaves the GPIO claim list for the PWM peripheral. Raising is duty
then enable, so a failed duty write never energizes; dropping to zero is
enable then duty, so the authoritative cut goes first."
```

---

### Task 3: The vent zeroes duty, best-effort

**Files:**
- Modify: `hardware/actuator/actuator.go` (`ventOnce`)
- Test: `hardware/actuator/pump_test.go` (extend)

**Interfaces:**
- Consumes: `SetPumpDuty`, `NewWithPump` from Task 2.

- [x] **Step 1: Write the failing tests**

```go
func TestVentZeroesDutyAndEnable(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	a, _ := actuator.NewWithPump(c, p)
	_ = a.SetPumpDuty(0.9)
	if err := a.EnterFullVentState(); err != nil { t.Fatal(err) }
	if c.State(actuator.PinPumpEnable) != gpio.Low { t.Fatal("enable not Low after vent") }
	if p.Duty() != 0 { t.Fatalf("duty = %v after vent, want 0", p.Duty()) }
}

func TestVentSucceedsWhenDutyWriteFails(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	a, _ := actuator.NewWithPump(c, p)
	_ = a.SetPumpDuty(0.9)
	p.SetDutyErr(errors.New("sysfs gone"))
	if err := a.EnterFullVentState(); err != nil {
		t.Fatalf("vent failed on duty-write error: %v — enable-low is the guarantee", err)
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low { t.Fatal("enable not Low after vent") }
}

func TestVentFailsWhenEnableWriteFails(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	c.SetErr(actuator.PinPumpEnable, errors.New("line gone"))
	a, _ := actuator.NewWithPump(c, p)
	if err := a.EnterFullVentState(); err == nil {
		t.Fatal("vent succeeded despite enable write failure")
	}
}
```

Covers Review Focus 3 — the second and third tests are a matched pair, and
together they are what pins "enable-low is the guarantee, duty-zero is not".
If `gpio.FakeChip` has no per-pin error injection, add `SetErr(pin, error)`
to it in this task.

- [x] **Step 2: Run to verify they fail**

Run: `go test ./hardware/actuator/ -run TestVent -v`
Expected: FAIL — vent does not touch the PWM line yet.

- [x] **Step 3: Implement**

In `ventOnce`, replace `set(PinPumpPWM, gpio.Low)` with a best-effort
`pump.SetDuty(0)` placed **after** `set(PinPumpEnable, gpio.Low)`. Log its
error and do not add it to `errs` — per the constraint, a duty failure must
not fail the vent. Skip it when `pump` is nil.

- [x] **Step 4: Run to verify they pass**

Run: `go test ./hardware/actuator/ -v -race`
Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add hardware/actuator/
git commit -m "feat(actuator): vent zeroes pump duty after dropping enable

Best-effort and deliberately not part of the vent's error set: an
unreachable sysfs file must not report a failed vent when the enable line
went low correctly."
```

---

### Task 4: `gpio.SysfsPWM`

**Files:**
- Create: `hardware/gpio/sysfspwm.go`
- Test: `hardware/gpio/sysfspwm_test.go`

**Interfaces:**
- Produces, both satisfying `PWMLine`:
```go
// Production entry point, rooted at /sys/class/pwm.
func OpenSysfsPWM(chip, channel int, period time.Duration) (*SysfsPWM, error)
// Same, rooted at an arbitrary directory. Exists so the file protocol is
// testable without hardware; OpenSysfsPWM calls it with "/sys/class/pwm".
func OpenSysfsPWMAt(root string, chip, channel int, period time.Duration) (*SysfsPWM, error)
```
  Plus `DefaultPWMPeriod` for the Pi PWM0 default. Task 5 and Task 6 use
  `OpenSysfsPWM`; only the tests in this task use `OpenSysfsPWMAt`.

- [x] **Step 1: Write the failing tests**

Drive the implementation against a temp directory standing in for
`/sys/class/pwm`, so the file protocol is tested without hardware. Add a
`root` parameter or package-level override for the sysfs base path to make
this possible.

```go
func TestSysfsPWMWritesDutyAsNanoseconds(t *testing.T) {
	root := t.TempDir() // layout: pwmchip0/{export,pwm0/{period,duty_cycle,enable,polarity}}
	// ... create the tree ...
	p, err := gpio.OpenSysfsPWMAt(root, 0, 0, 20*time.Millisecond)
	if err != nil { t.Fatal(err) }
	if err := p.SetDuty(0.25); err != nil { t.Fatal(err) }
	if got := readFile(t, root, "pwmchip0/pwm0/duty_cycle"); got != "5000000" {
		t.Fatalf("duty_cycle = %q, want %q (25%% of 20ms in ns)", got, "5000000")
	}
}

func TestSysfsPWMMissingChipErrors(t *testing.T) {
	if _, err := gpio.OpenSysfsPWMAt(t.TempDir(), 0, 0, 20*time.Millisecond); err == nil {
		t.Fatal("OpenSysfsPWMAt with no pwmchip0 = nil, want error")
	}
}

func TestSysfsPWMCloseZeroesAndDisables(t *testing.T) {
	// duty_cycle == "0" and enable == "0" after Close
}
```

The missing-chip test is what makes a dev machine fall back to dry-run.

- [x] **Step 2: Run to verify they fail**

Run: `go test ./hardware/gpio/ -run TestSysfsPWM -v`
Expected: FAIL — `undefined: gpio.OpenSysfsPWMAt`.

- [x] **Step 3: Implement**

Write `period` before `duty_cycle` (the kernel rejects a duty exceeding the
current period). Set `polarity` to `normal`, then `enable` to 1. `SetDuty`
writes `round(fraction * period.Nanoseconds())`. Export is idempotent:
treat `EEXIST` on the `export` write as success, and retry the `pwmN`
directory open briefly for the udev permissions race.

- [x] **Step 4: Run to verify they pass**

Run: `go test ./hardware/gpio/ -v -race`
Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add hardware/gpio/sysfspwm.go hardware/gpio/sysfspwm_test.go
git commit -m "feat(gpio): sysfs hardware PWM, tested against a temp sysfs tree

The real /sys/class/pwm path is still unexercised — no hardware here."
```

---

### Task 5: `machine` wiring, `SetIntensity` and `Pulse`

**Files:**
- Modify: `machine/actuator_machine.go`
- Test: `machine/actuator_machine_test.go` (create)

**Interfaces:**
- Consumes: `actuator.NewWithPump`, `SetPumpDuty`, `PumpDuty` (Task 2);
  `gpio.OpenSysfsPWM` (Task 4); `gpio.NewFakePWM` (Task 1).
- Produces: `Open(chipPath string) (*ActuatorMachine, error)` unchanged in
  signature; plus `OpenWith(chip gpio.Chip, pump gpio.PWMLine) (*ActuatorMachine, error)`
  for tests.

- [x] **Step 1: Write the failing tests**

```go
func TestSetIntensityDrivesDuty(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, err := machine.OpenWith(c, p)
	if err != nil { t.Fatal(err) }
	if err := m.SetIntensity(0.4); err != nil { t.Fatal(err) }
	if p.Duty() != 0.4 { t.Fatalf("duty = %v, want 0.4", p.Duty()) }
}

func TestPulseRestoresPreviousDuty(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, _ := machine.OpenWith(c, p)
	_ = m.SetIntensity(0.3)
	if err := m.Pulse(0.9, 20*time.Millisecond); err != nil { t.Fatal(err) }
	if p.Duty() != 0.3 { t.Fatalf("duty after pulse = %v, want 0.3 restored", p.Duty()) }
}

func TestPulseDoesNotRestoreAfterVent(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, _ := machine.OpenWith(c, p)
	_ = m.SetIntensity(0.3)
	done := make(chan error, 1)
	go func() { done <- m.Pulse(0.9, 200*time.Millisecond) }()
	time.Sleep(50 * time.Millisecond)
	if err := m.SafeState(); err != nil { t.Fatal(err) }
	if err := <-done; err != nil { t.Fatal(err) }
	if p.Duty() != 0 {
		t.Fatalf("duty = %v after vent during pulse, want 0 — the vent must win", p.Duty())
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Fatal("enable High after vent during pulse")
	}
}

func TestVentDuringPulseIsNotBlocked(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, _ := machine.OpenWith(c, p)
	go func() { _ = m.Pulse(0.9, 2*time.Second) }()
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	if err := m.SafeState(); err != nil { t.Fatal(err) }
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Fatalf("SafeState blocked %v behind Pulse; a safeword must not wait out a pulse", d)
	}
}

func TestStimulationMethodsStillNotImplemented(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, _ := machine.OpenWith(c, p)
	for name, err := range map[string]error{
		"Tens":       m.Tens(0.5, time.Second),
		"SetPattern": m.SetPattern("wave"),
		"Speak":      m.Speak("hi"),
	} {
		if !errors.Is(err, harness.ErrNotImplemented) {
			t.Fatalf("%s = %v, want ErrNotImplemented", name, err)
		}
	}
}
```

Covers Review Focus 1 and 2 — the two tests that matter most in this plan.

- [x] **Step 2: Run to verify they fail**

Run: `go test ./machine/ -v`
Expected: FAIL — `undefined: machine.OpenWith`; `SetIntensity` returns
`ErrNotImplemented`.

- [x] **Step 3: Implement**

`SetIntensity` → `act.SetPumpDuty(level)`.

`Pulse`: read `PumpDuty()`, set `intensity`, sleep **outside any actuator
lock**, then restore — but only if no vent happened meanwhile. Implement that
with a vent counter on `ActuatorMachine`: read it before the sleep, compare
after, and skip the restore if it moved. `SafeState` increments it. The
sleep must not hold the actuator mutex, or `SafeState` blocks behind it.

`Open` claims the chip and `gpio.OpenSysfsPWM`, and fails if either is
unavailable so `selectExecutor` falls back to dry-run. Update the package
doc comment: pump amplitude is now real; TENS, urethral and pulser are not.

- [x] **Step 4: Run to verify they pass**

Run: `go test ./machine/ -v -race`
Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add machine/
git commit -m "feat(machine): SetIntensity drives real pump duty; Pulse yields to a vent

Pulse sleeps outside the actuator lock so a safeword's SafeState is never
blocked behind it, and a vent counter stops a pulse restoring duty after
the machine has already been vented."
```

---

### Task 6: `cmd/estop` claims the PWM channel

**Files:**
- Modify: `cmd/estop/main.go` (around `:126`)
- Test: `cmd/estop/main_test.go` (extend)

**Interfaces:**
- Consumes: `actuator.NewWithPump` (Task 2), `gpio.OpenSysfsPWM` (Task 4),
  `gpio.NewFakePWM` (Task 1).

- [x] **Step 1: Write the failing test**

```go
func TestLatchZeroesPumpDuty(t *testing.T) {
	// Build the estop server with a fake chip and a FakePWM, as --simulate does,
	// trip the latch, and assert both:
	//   enable Low  (the guarantee)
	//   duty 0      (the reinforcement)
}
```

- [x] **Step 2: Run to verify it fails**

Run: `go test ./cmd/estop/ -run TestLatchZeroesPumpDuty -v`
Expected: FAIL — estop builds its actuator with no PWM line.

- [x] **Step 3: Implement**

Swap `actuator.New(s.chip)` for `actuator.NewWithPump(s.chip, pump)`. In
`--simulate`, `pump` is `gpio.NewFakePWM()`, alongside the existing
`NewFakeChip`. On real hardware it is `gpio.OpenSysfsPWM`; if that fails,
**estop must still start** with `pump` nil — a missing PWM channel must never
stop the emergency stop from running, since enable-low is the real cut. Log
it loudly.

- [x] **Step 4: Run to verify it passes**

Run: `go test ./cmd/estop/ -v -race`
Expected: PASS, including the existing safe-state tests.

- [x] **Step 5: Commit**

```bash
git add cmd/estop/
git commit -m "feat(estop): claim the pump PWM channel and zero it on latch

Keeps 'owns every output line' true now that pin 18 is a PWM channel.
estop still starts when the channel is unavailable: enable-low is the
guarantee and must never depend on sysfs."
```

---

### Task 7: Document the untested path

**Files:**
- Modify: `machine/actuator_machine.go` (package doc), `README.md`

- [x] **Step 1: Update the package doc and README**

Replace the "only SafeState is wired to real hardware today" paragraph. State
what is now real (pump duty and enable), what is not (TENS, urethral,
pulser), that the sysfs path has **never run on hardware**, that
`dtoverlay=pwm` is required, and that this layer is Pi-only.

- [x] **Step 2: Full verification**

Run: `go build ./... && go vet ./... && go test ./... -race`
Expected: build exit 0, vet clean, every package ok.

- [x] **Step 3: Commit**

```bash
git add machine/actuator_machine.go README.md
git commit -m "docs: pump amplitude is real; the sysfs path is still untested"
```

---

## What this plan does not do

- **Does not verify the real sysfs path.** No hardware, no `pwmchip0`.
  Tasks 4 and 7 both say so; the commit and the PR must repeat it.
- **Does not bound duty at runtime.** `SetIntensity(1.0)` runs the pump at
  full duty indefinitely with nothing watching pressure. estop's
  `PressureMonitor` is the only backstop and, because estop owns every line,
  it cannot run during a live session at all. This follows Morris's standing
  decision to defer safety.
- **Does not touch the chat path's safety.** The SafetyGuardian stays out.
- **Does not fix `kill -9`.** Exported sysfs PWM survives process death;
  that needs `ExecStopPost=` on the systemd unit. See the shutdown plan.
