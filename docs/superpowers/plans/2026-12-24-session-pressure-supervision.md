# Session Pressure Supervision Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A live session reads vacuum pressure continuously, cuts the pump to zero when it crosses the warning threshold, and vents and ends itself when pressure keeps climbing, climbs fast, or stops being readable.

**Architecture:** A `Supervisor` in `harness/` polls an `adc.Reader` on its own goroutine and publishes a rung (Watching / BackedOff / Stopping) behind a mutex it never holds across a read or a sleep. `Session.execCapped` — already the last gate before hardware — consults the rung: BackedOff forces the effective cap to zero, Stopping refuses the action and ends the session through the same `SafeState()` path as a safeword. No IPC, no model call on the safety path.

**Tech Stack:** Go 1.21, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-24-session-pressure-supervision-design.md`

## Global Constraints

- Go 1.21. Standard library only; no new dependencies.
- Every pressure is mmHg, negative gauge pressure.
- `warning_threshold_mmhg` = **60**, `max_pressure_mmhg` = **70**, hysteresis = **5.0** (so recovery is below **55**), poll rate = **20 Hz**. All four already exist in `config/harness.yaml` or `safety/limits`; read them, do not redeclare them.
- **78 mmHg belongs to `cmd/estop` and must not appear in session code.** The front end rails at ~78.8; a session must not decide on saturated readings.
- A pressure channel pinned at the rail makes `ReadPressure` return **-1.0**. A negative reading is a fault, never a low pressure.
- Watched channels are the pressure channels, `adc.IsPressureChannel` → 0, 1, 2. The **worst (highest)** valid reading governs the rung.
- The supervisor never calls the LLM and never holds a lock across a read, a sleep or a hardware call. A vent must never wait on it.
- Thresholds ratchet **down** only within a session, mirroring `Plan.LimitIntensity`.
- Values this plan pins that the spec left to the builder: climb limit **10 mmHg/s** measured over a **500 ms** window; hold period **2 s**, **3** holds before a failed back-off becomes a stop; **3** consecutive faults on a channel before a fault becomes a stop.

## Review Focus

Failure modes the spec implies that no task's happy path exercises, most likely first. Each has its test in the task that owns the code.

1. **A reading exactly on the threshold.** 60.0 is "at or above", so it must back off, not pass. Off-by-one here silently removes the whole first rung. Task 1.
2. **A rail-pinned reading treated as low pressure.** -1.0 is below every threshold; read naively the machine speeds up exactly when the sensor has failed. Task 2.
3. **A vent blocked by a polling supervisor.** The `Pulse` defect on the previous branch is the precedent: a lock held across a sleep delayed the one operation that must never wait. Task 3.
4. **A supervisor outliving its session.** A goroutine still polling, or still acting on a machine whose lines were released, after the session ended. Task 4.
5. **A threshold raised mid-session.** Settings are hot-swapped into the manager, so a lowered ceiling must not be undone by a later save. Task 5.

---

### Task 1: The rungs and the threshold decision

**Files:**
- Create: `harness/pressure.go`
- Test: `harness/pressure_test.go`

**Interfaces:**
- Produces:
  - `type Rung int` with `RungWatching`, `RungBackedOff`, `RungStopping` in that order, and `func (Rung) String() string` returning `"watching"`, `"backed_off"`, `"stopping"`.
  - `type Thresholds struct { WarnMmHg, StopMmHg, HysteresisMmHg, ClimbMmHgPerSec float64 }`
  - `func DefaultThresholds() Thresholds` — 60, 70, 5, 10.
  - `func (t Thresholds) RungFor(mmHg float64, current Rung) Rung` — the pure decision for one reading, with hysteresis applied relative to `current`.
  - `func (t Thresholds) Validate() error` — refuses warn >= stop, any non-positive field, or a stop at or above 78.

- [ ] **Step 1: Write the failing tests**

```go
func TestRungForBoundaries(t *testing.T) // table, current=RungWatching:
//  59.9 -> RungWatching ; 60.0 -> RungBackedOff ; 60.1 -> RungBackedOff
//  69.9 -> RungBackedOff ; 70.0 -> RungStopping  ; 70.1 -> RungStopping
func TestRungForHysteresisHoldsUntilBelowFiftyFive(t *testing.T)
//  current=RungBackedOff: 59.0 -> RungBackedOff ; 55.0 -> RungBackedOff
//  54.9 -> RungWatching
func TestRungForNeverLeavesStopping(t *testing.T)
//  current=RungStopping, reading 0.0 -> RungStopping
func TestValidateRefusesAStopAtTheDaemonsThreshold(t *testing.T)
//  Thresholds{60, 78, 5, 10}.Validate() != nil
func TestValidateRefusesWarnAboveStop(t *testing.T)
```

`TestRungForBoundaries` is Review Focus 1.

- [ ] **Step 2: Run them to verify they fail**

Run: `go test ./harness/ -run 'TestRungFor|TestValidate' -v`
Expected: FAIL — `undefined: Thresholds`.

- [ ] **Step 3: Implement the types and the two methods in `harness/pressure.go`**

`RungFor` compares against `WarnMmHg` and `StopMmHg` with `>=`, and when `current` is `RungBackedOff` requires `mmHg < WarnMmHg - HysteresisMmHg` to return `RungWatching`. `RungStopping` is terminal: it is never left.

- [ ] **Step 4: Run them to verify they pass**

Run: `go test ./harness/ -run 'TestRungFor|TestValidate' -v -race`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add harness/pressure.go harness/pressure_test.go
git commit -m "feat(pressure): the rungs, their boundaries and the hysteresis band"
```

---

### Task 2: Sampling the sensors, and what a fault is

**Files:**
- Modify: `harness/pressure.go`
- Test: `harness/pressure_test.go`

**Interfaces:**
- Consumes: Task 1's `Thresholds`.
- Produces:
  - `type Sample struct { MmHg float64; Channel int; Fault error; At time.Time }` — `MmHg` is the worst valid reading and `Channel` the one it came from; `Fault` is non-nil when no channel could be trusted.
  - `func TakeSample(r adc.Reader, channels []int, now time.Time) Sample` — reads every channel, returns the highest valid reading. A negative reading or a read error makes that channel faulted; when **every** channel is faulted, `Fault` is set. Named `TakeSample`, not `Sample`: a package cannot hold a type and a function of the same name.
  - `func PressureChannels() []int` — `{0, 1, 2}`, from `adc.IsPressureChannel`.

- [ ] **Step 1: Write the failing tests**

```go
func TestTakeSampleTakesTheWorstChannel(t *testing.T)
//  fake.SetPressure(0, 20); (1, 65); (2, 30) -> MmHg 65 (±0.5), Channel 1
func TestTakeSampleTreatsARailPinnedReadingAsAFaultNotALowPressure(t *testing.T)
//  fake.SetRaw(0, adc.RailRaw) so ReadPressure(0) == -1.0
//  with channels 1 and 2 reading 10: MmHg is 10, NOT -1; Fault is nil
func TestTakeSampleFaultsOnlyWhenEveryChannelIsUnusable(t *testing.T)
//  all three rail-pinned -> Fault != nil
//  one rail-pinned, two readable -> Fault == nil
func TestTakeSampleCountsAReadErrorAsAFaultedChannel(t *testing.T)
//  fake.SetError(0, errors.New("spi")) ; 1 and 2 readable -> Fault nil, MmHg from 1/2
//  SetError on all three -> Fault != nil
```

`TestTakeSampleTreatsARailPinnedReadingAsAFaultNotALowPressure` is Review Focus 2: with the naive `max()` the fake's -1.0 would win nothing, but a *single* rail-pinned channel read as 0 or ignored silently narrows supervision to two sensors — the assertion is that it is excluded from the max and still not mistaken for safe.

- [ ] **Step 2: Run them to verify they fail**

Run: `go test ./harness/ -run TestTakeSample -v`
Expected: FAIL — `undefined: TakeSample`.

- [ ] **Step 3: Implement `TakeSample` and `PressureChannels` in `harness/pressure.go`**

A channel is faulted when `ReadPressure` errors or returns < 0. Track the highest valid reading; if none, set `Fault` to an error naming how many channels failed and the last error seen.

- [ ] **Step 4: Run them to verify they pass**

Run: `go test ./harness/ -run TestTakeSample -v -race`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add harness/pressure.go harness/pressure_test.go
git commit -m "feat(pressure): sample every channel, and never read a railed sensor as safe"
```

---

### Task 3: The supervisor goroutine

**Files:**
- Modify: `harness/pressure.go`
- Test: `harness/pressure_test.go`

**Interfaces:**
- Consumes: Tasks 1 and 2.
- Produces:
  - `type Supervisor struct` with unexported fields.
  - `func NewSupervisor(r adc.Reader, t Thresholds, rateHz int) *Supervisor`
  - `func (s *Supervisor) Run(ctx context.Context) error` — polls until `ctx` is done, then returns nil.
  - `func (s *Supervisor) Rung() Rung` — the current rung; safe for concurrent use.
  - `func (s *Supervisor) Last() Sample` — the most recent sample.
  - `func (s *Supervisor) Reason() string` — why it is on its current rung, with the reading and the threshold in it, empty on `RungWatching`.
  - `func (s *Supervisor) Observe(sm Sample) Rung` — advances the state machine by one sample. Exported so the state machine is testable without a clock or a goroutine; `Run` is a loop over `TakeSample` + `Observe`.
  - `var holdPeriod = 2 * time.Second`, `var holdsBeforeStop = 3`, `var faultsBeforeStop = 3` — vars, not consts, so tests can shorten them.

- [ ] **Step 1: Write the failing tests**

```go
func TestObserveBacksOffThenRecovers(t *testing.T)
//  60 -> RungBackedOff ; 54 -> RungWatching
func TestObserveStopsWhenBackingOffDoesNotWork(t *testing.T)
//  holdsBeforeStop samples at 60, holdPeriod apart -> RungStopping
func TestObserveStopsOnAFastClimbStraightFromWatching(t *testing.T)
//  20 then 30 mmHg 500ms apart = 20 mmHg/s > 10 -> RungStopping, never RungBackedOff
func TestObserveToleratesATransientFault(t *testing.T)
//  faultsBeforeStop-1 faulted samples then a good one -> RungWatching
func TestObserveStopsOnASustainedFault(t *testing.T)
//  faultsBeforeStop faulted samples -> RungStopping
func TestReasonNamesTheReadingAndTheThreshold(t *testing.T)
//  after 65 -> Reason() contains "65" and "60"
func TestRunStopsWhenContextIsCancelled(t *testing.T)
//  Run returns nil within 1s of cancel
func TestRunNeverBlocksAVent(t *testing.T)
//  Run at 200Hz against a FakeReader while another goroutine calls a
//  func() that must complete 1000 times in under a second; -race clean
```

`TestRunNeverBlocksAVent` is Review Focus 3.

- [ ] **Step 2: Run them to verify they fail**

Run: `go test ./harness/ -run 'TestObserve|TestReason|TestRun' -v`
Expected: FAIL — `undefined: NewSupervisor`.

- [ ] **Step 3: Implement `Supervisor` in `harness/pressure.go`**

`Observe` is the only place the rung changes. Climb rate is `(mmHg - previous) / seconds` using the stored previous sample, evaluated only when the gap is <= the climb window (500 ms); a longer gap starts a new baseline rather than reporting a huge rate. Hold counting advances when a sample is `RungBackedOff` and at least `holdPeriod` has passed since the last counted hold. `Run` loops on a ticker at `rateHz`, calling `TakeSample` then `Observe`, and takes the mutex only to store the result.

- [ ] **Step 4: Run them to verify they pass**

Run: `go test ./harness/ -run 'TestObserve|TestReason|TestRun' -v -race`
Expected: PASS, no race.

- [ ] **Step 5: Commit**

```bash
git add harness/pressure.go harness/pressure_test.go
git commit -m "feat(pressure): the supervisor, its holds, its climb rate and its fault tolerance"
```

---

### Task 4: The session acts on the rung

**Files:**
- Modify: `harness/session.go` (`cap` at 618, `execCapped` at 641, `stopNow` at 587, `Progress` at 25)
- Test: `harness/session_pressure_test.go` (create)

**Interfaces:**
- Consumes: Task 3's `Supervisor`.
- Produces:
  - `func (s *Session) SetSupervisor(sup *Supervisor)` — nil is a session with no supervision, which is dry-run and every existing test.
  - `stopNow` gains a `safeword bool` parameter: `func (s *Session) stopNow(reason string, safeword bool) Turn`. Existing callers pass `true`; the pressure stop passes `false`, so `Watch.Safeword` reports who stopped it.
  - `Progress` gains `PressureMmHg float64` (`json:"pressure_mmhg"`) and `PressureRung string` (`json:"pressure_rung"`).

- [ ] **Step 1: Write the failing tests**

```go
func TestBackedOffForcesTheCapToZero(t *testing.T)
//  supervisor pinned at RungBackedOff; execCapped(set_intensity 0.8)
//  -> the executor sees level 0.0, and the Result reports the clamp
func TestStoppingRefusesTheActionAndEndsTheSession(t *testing.T)
//  supervisor at RungStopping; execCapped(pulse 0.5)
//  -> no pulse reaches the executor; s.Done() is true
func TestAPressureStopIsNotReportedAsASafeword(t *testing.T)
//  after a pressure stop: LastWatch().Safeword == false,
//  LastWatch().Reason contains the reading and the threshold
func TestAPressureStopVentsThroughSafeState(t *testing.T)
//  the executor records an end_session action
func TestAFailedVentOnAPressureStopTellsTheUserToCutPower(t *testing.T)
//  executor returns OK=false -> turn text contains "cut power at the switch"
func TestProgressReportsTheRungAndTheReading(t *testing.T)
func TestASessionWithNoSupervisorIsUnaffected(t *testing.T)
//  nil supervisor: execCapped behaves exactly as before
func TestSupervisorIsNotConsultedAfterTheSessionEnds(t *testing.T)
//  once Done(), execCapped makes no further Rung() calls (counting fake)
```

`TestSupervisorIsNotConsultedAfterTheSessionEnds` is Review Focus 4.

- [ ] **Step 2: Run them to verify they fail**

Run: `go test ./harness/ -run 'TestBackedOff|TestStopping|TestAPressure|TestAFailed|TestProgressReports|TestASession|TestSupervisorIsNot' -v`
Expected: FAIL — `undefined: SetSupervisor`.

- [ ] **Step 3: Implement**

In `cap`, when the supervisor's rung is `RungBackedOff`, return 0 regardless of the plan and game ceilings — and record the back-off against the session ceiling so it ratchets down, per the spec's recovery rule. In `execCapped`, check `RungStopping` **before** the cap arithmetic and before the executor, and route it to `stopNow(sup.Reason(), false)`. A cap of 0 must clamp rather than skip: the action still goes to the executor at 0, so duty tracking records the zero.

- [ ] **Step 4: Run them to verify they pass**

Run: `go test ./harness/ -v -race`
Expected: PASS, including every pre-existing session test.

- [ ] **Step 5: Commit**

```bash
git add harness/session.go harness/session_pressure_test.go
git commit -m "feat(pressure): back off to zero, and stop a session the sensor says to stop"
```

---

### Task 5: Thresholds from config, ratcheting down only

**Files:**
- Modify: `config/config.go`, `config/clamp.go`
- Modify: `harness/pressure.go` (a constructor from config values)
- Test: `harness/pressure_config_test.go` (create)

**Interfaces:**
- Consumes: Task 1's `Thresholds`.
- Produces:
  - `func ThresholdsFromConfig(warn, stop float64) (Thresholds, error)` — builds and validates, keeping the defaults for hysteresis and climb.
  - `func (s *Supervisor) Tighten(t Thresholds) error` — replaces the thresholds only where the new values are lower. A higher warn or stop is refused with an error naming the field, and nothing is applied.

- [ ] **Step 1: Write the failing tests**

```go
func TestThresholdsFromConfigUsesTheFileValues(t *testing.T)
//  (60, 70) -> WarnMmHg 60, StopMmHg 70
func TestThresholdsFromConfigRefusesAStopAboveTheSensorRail(t *testing.T)
//  (60, 90) -> error
func TestTightenLowersButNeverRaises(t *testing.T)
//  from (60,70): Tighten(50,65) applies; Tighten(65,70) refused, 50 kept
func TestTightenRefusesWithoutApplyingEitherField(t *testing.T)
//  Tighten(50, 90): error, and WarnMmHg is still 60 — no partial application
```

`TestTightenLowersButNeverRaises` is Review Focus 5.

- [ ] **Step 2: Run them to verify they fail**

Run: `go test ./harness/ -run 'TestThresholdsFromConfig|TestTighten' -v`
Expected: FAIL — `undefined: ThresholdsFromConfig`.

- [ ] **Step 3: Implement both functions**

`Tighten` validates the candidate first and applies all-or-nothing, so a refused call leaves every field as it was.

- [ ] **Step 4: Run them to verify they pass**

Run: `go test ./harness/ ./config/ -v -race`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add harness/pressure.go harness/pressure_config_test.go config/
git commit -m "feat(pressure): thresholds from harness.yaml, and a ratchet that only tightens"
```

---

### Task 6: Wiring, the start-up refusal, and what the screen shows

**Files:**
- Modify: `machine/actuator_machine.go` (`Open` at 55, `OpenWith` at 97)
- Modify: `cmd/chat/main.go` (`selectExecutor` at 170)
- Modify: `cmd/chat/ui.go` (near the duty figures at 323)
- Modify: `config/harness.yaml` (the header comment at 23-24)
- Test: `cmd/chat/pressure_wiring_test.go` (create)

**Interfaces:**
- Consumes: Tasks 3 and 5.
- Produces:
  - `func OpenWithSensor(chipPath, spiDevice string, speedHz int) (*ActuatorMachine, adc.Reader, error)` — `Open` plus the ADC. `Open` keeps its signature and returns a nil reader, so `cmd/estop` and existing callers are untouched.
  - `func (m *ActuatorMachine) Reader() adc.Reader`

- [ ] **Step 1: Write the failing tests**

```go
func TestLiveModeRefusesToStartWhenEveryChannelIsFaulted(t *testing.T)
//  a FakeReader with all pressure channels railed -> the live path reports
//  the fault and falls back to dry-run rather than starting blind
func TestLiveModeStartsWhenTheSensorReads(t *testing.T)
func TestDryRunNeedsNoSensor(t *testing.T)
//  HARDWARE_LIVE unset: no ADC is opened, no supervisor is started
```

- [ ] **Step 2: Run them to verify they fail**

Run: `go test ./cmd/chat/ -run TestLiveMode -v`
Expected: FAIL — `undefined: OpenWithSensor`.

- [ ] **Step 3: Implement the wiring**

`selectExecutor` opens the ADC after the GPIO claim succeeds, samples once, and on a total fault logs the reason and falls back to dry-run — the same shape as the existing "live requested, no GPIO" fallback, which must keep its current log lines. On success it starts the supervisor on a goroutine tied to the server context and hands it to each session via `SetSupervisor`. The supervisor's goroutine must stop before `ventOnce` releases the lines.

- [ ] **Step 4: Show the rung in the UI**

Beside the duty figures, in the same large type: the rung and the current reading in mmHg. `backed_off` and `stopping` take the signal colour; `watching` stays quiet. One glow colour per device per page, per the project's UI rule.

- [ ] **Step 5: Correct the config header**

`config/harness.yaml` lines 23-24 say `warning_threshold_mmhg` "and anti_detachment_threshold_mmhg are stored and clamped but not yet read by any check." After this change only `anti_detachment_threshold_mmhg` is. Fix the sentence.

- [ ] **Step 6: Full verification**

Run: `go build ./... && go vet ./... && go test ./... -race`
Expected: build and vet clean; every package ok.

- [ ] **Step 7: Commit**

```bash
git add machine/ cmd/chat/ config/harness.yaml
git commit -m "feat(pressure): open the sensor with the machine, refuse to start blind, show the rung"
```

---

## Out of scope, and why

**Single hardware ownership.** `cmd/estop` still claims every output line, so it and a session still cannot run together, and the physical button is still unarmed during a session. That merge is January's work, with the board present: a wrong line claim shows up there as a solenoid that does not move, rather than as a test that passes.

**Whether the readings are true.** Every mmHg here rests on a conversion never checked against a gauge. It joins the bench checkout at `docs/superpowers/plans/2026-12-17-estop-slice0.md` Task 10 Step 8.
