# E-Stop Slice 0 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A standalone Go binary on the Raspberry Pi 4 that owns the emergency-stop button, the actuator output pins and the pressure ADC, and drives the machine to the spec 5.5 full-vent safe state on button press or an 80 mmHg over-pressure, latched until explicit reset.

**Architecture:** Three layers with injectable hardware. `hardware/gpio` and `hardware/adc` wrap the physical devices behind small interfaces, each with a fake. `hardware/actuator` implements the spec 5.5 vent sequence against those interfaces. `estop` holds the latch state machine and the two trigger sources (button edge, pressure trip). Everything above the device drivers is tested off-hardware against fakes; nothing in this slice needs a Pi to run its tests.

**Tech Stack:** Go 1.21, `github.com/warthog618/go-gpiocdev` (pure Go, libgpiod v2 character device), Linux `spidev` ioctl for the MCP3008, stdlib `testing`.

**Spec:** `docs/superpowers/specs/2026-12-17-go-hardware-port-design.md`

**Scope note:** the spec's Slice 0 lists a Go `FakePlant` ported from
`tests/pneumatics/FakePlant.h`. That fixture models chamber *dynamics* — how
pressure responds to valve and pump state over time — which nothing in this
slice needs: the e-stop drives pins and reads an ADC, it does not regulate.
This plan delivers `gpio.FakeChip` and `adc.FakeReader` instead, which is what
these tests require. `FakePlant` proper belongs to Slice 1, where
`PneumaticController` needs a plant to control.

## Global Constraints

- Target: Raspberry Pi 4, `GOOS=linux GOARCH=arm64`. No cgo.
- Module path: `github.com/morris/vacuum-agents`.
- Pin numbers are BCM: SOL1=17, SOL2=27, SOL3=22, SOL4=23, SOL5=24, PUMP_ENABLE=25, PUMP_PWM=18, PULSER_PWM=15, ESTOP_BUTTON=21, TENS_ENABLE=5, TENS_PHASE=6, TENS_PWM=12, TENS_FAULT=16, URETHRAL_ENABLE=19, URETHRAL_PHASE=20, URETHRAL_PWM=13, URETHRAL_FAULT=4.
- E-stop button line: input, **active-low**, **pull-up bias**, consumer string `VacuumController-EmergencyStop`, chip `/dev/gpiochip0`.
- No safety threshold may differ from `/home/morris/apps/src/safety/SafetyConstants.h`. Changing a value is a bug, not an improvement.
- Emergency stop pressure trip: **80.0 mmHg**. Max valid pressure 200.0 mmHg, min valid 0.0 mmHg.
- ADC: reference 3.3 V, resolution 1024, pressure-divider ratio 20.0/30.0, rail-pinned raw threshold 1020, default slope 16.67 mmHg/V, default offset -3.33 mmHg. Pressure channels are 0-2; channel 0 is the outer V-seal chamber.
- Sensor timeout 1000 ms; max 3 consecutive errors.
- This binary has **no** web server, no database, no agent, and no dependency on either.

## Review Focus

Five conditions the spec implies that no obvious happy-path test covers. Each has its test pinned to the task that owns the code.

1. **ADC read failure during pressure monitoring** must trip the E-stop after `MAX_CONSECUTIVE_ERRORS`, never be treated as "pressure fine". Covered in Task 7.
2. **Rail-pinned ADC** (`raw >= 1020`) returns -1.0 from the conversion. A naive comparison `-1.0 < 80.0` reads as safe. It must trip. Covered in Task 3 and Task 7.
3. **Button line read error** must not be silently swallowed in a way that masks a press, and must not latch the last-state so a press is lost. Covered in Task 6.
4. **Re-triggering while already latched** must be idempotent, must not re-run the vent sequence in a way that fights a reset in progress, and must not deadlock. Covered in Task 5.
5. **Reset attempted while the trip condition is still true** (button still held, or pressure still above 80 mmHg) must be refused. Covered in Task 8.

---

### Task 1: Safety limits, pinned to the C++ original

**Files:**
- Create: `safety/limits/limits.go`
- Test: `safety/limits/limits_test.go`

**Interfaces:**
- Produces: exported `const` values in package `limits`, all `float64` unless noted: `MaxPressureStimulationMmHg`, `MaxPressureTherapeuticMmHg`, `WarningThresholdMmHg`, `EmergencyStopPressureMmHg`, `TissueDamageRiskMmHg`, `MinValidPressure`, `MaxValidPressure`, `DefaultDetachmentThresholdMmHg`, `DefaultHysteresisMmHg`, `MinSealPressureMmHg`, `CriticalSealThresholdMmHg`; and `int` values `MaxResealAttempts`, `ResealAttemptDurationMs`, `ResealCooldownMs`, `CriticalPhaseResponseDelayMs`, `CriticalPhaseMonitoringRateHz`, `MonitoringIntervalMs`, `DefaultMonitoringRateHz`, `AntiDetachmentMonitoringRateHz`, `SensorTimeoutMs`, `AntiDetachmentResponseDelayMs`, `MaxConsecutiveErrors`, `PressureHistorySize`.

- [ ] **Step 1: Write the failing test**

`TestLimitsMatchCppSource` asserts each constant against the literal from `SafetyConstants.h`:

```go
func TestLimitsMatchCppSource(t *testing.T) {
    if limits.EmergencyStopPressureMmHg != 80.0 { t.Errorf(...) }
    if limits.MaxPressureStimulationMmHg != 75.0 { t.Errorf(...) }
    if limits.WarningThresholdMmHg != 60.0 { t.Errorf(...) }
    if limits.TissueDamageRiskMmHg != 150.0 { t.Errorf(...) }
    if limits.MaxValidPressure != 200.0 { t.Errorf(...) }
    if limits.MaxConsecutiveErrors != 3 { t.Errorf(...) }
    if limits.CriticalPhaseMonitoringRateHz != 200 { t.Errorf(...) }
    if limits.CriticalPhaseResponseDelayMs != 25 { t.Errorf(...) }
    // ...one assertion per constant listed in Interfaces
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./safety/limits/ -run TestLimitsMatchCppSource -v`
Expected: FAIL — package does not compile, `limits` undefined.

- [ ] **Step 3: Implement the constants in `safety/limits/limits.go`**

Values copied verbatim from `/home/morris/apps/src/safety/SafetyConstants.h`. Each constant carries the C++ line it came from as a comment.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./safety/limits/ -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add safety/limits/
git commit -m "feat(safety): pin safety limits to C++ SafetyConstants.h"
```

---

### Task 2: GPIO abstraction and fake

**Files:**
- Create: `hardware/gpio/gpio.go`, `hardware/gpio/fake.go`, `hardware/gpio/gpiocdev.go`
- Test: `hardware/gpio/fake_test.go`

**Interfaces:**
- Produces:
  - `type Level bool` with `High Level = true`, `Low Level = false`
  - `type Chip interface { RequestOutput(offset int, initial Level) (OutputLine, error); RequestInputActiveLowPullUp(offset int) (InputLine, error); Close() error }`
  - `type OutputLine interface { Set(Level) error; Close() error }`
  - `type InputLine interface { Active() (bool, error); Close() error }`
  - `func NewFakeChip() *FakeChip`, with `(*FakeChip) State(offset int) Level`, `(*FakeChip) SetInputActive(offset int, active bool)`, `(*FakeChip) SetReadError(offset int, err error)`, `(*FakeChip) Writes() []Write` where `type Write struct { Offset int; Level Level }` recording every `Set` in order.
  - `func OpenChip(path string, consumer string) (Chip, error)` — the go-gpiocdev implementation.

- [ ] **Step 1: Write the failing test**

```go
func TestFakeChipRecordsWriteOrder(t *testing.T)   // Set calls appear in Writes() in order
func TestFakeChipInputActiveLow(t *testing.T)      // SetInputActive(21,true) -> Active() == true
func TestFakeChipReadErrorPropagates(t *testing.T) // SetReadError -> Active() returns that error
func TestFakeChipDoubleRequestFails(t *testing.T)  // requesting offset 17 twice returns an error
```

The double-request test encodes the libgpiod rule that a line has exactly one owner.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./hardware/gpio/ -v`
Expected: FAIL — `gpio` undefined.

- [ ] **Step 3: Implement the interfaces and `FakeChip` in `hardware/gpio/gpio.go` and `hardware/gpio/fake.go`**

`FakeChip` is safe for concurrent use; the monitors in later tasks read it from their own goroutines.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./hardware/gpio/ -v`
Expected: PASS

- [ ] **Step 5: Implement `OpenChip` in `hardware/gpio/gpiocdev.go`**

Wraps `go-gpiocdev`. `RequestInputActiveLowPullUp` uses `gpiocdev.AsInput`, `gpiocdev.AsActiveLow`, `gpiocdev.WithPullUp`. Build-tagged `linux`; no test, it is covered by the hardware checkout in Task 10.

- [ ] **Step 6: Add the dependency and verify the build**

Run: `go get github.com/warthog618/go-gpiocdev && go build ./... && GOOS=linux GOARCH=arm64 go build ./...`
Expected: both succeed.

- [ ] **Step 7: Commit**

```bash
git add hardware/gpio/ go.mod go.sum
git commit -m "feat(hardware): GPIO line abstraction with fake and gpiocdev backend"
```

---

### Task 3: MCP3008 conversion math

**Files:**
- Create: `hardware/adc/convert.go`
- Test: `hardware/adc/convert_test.go`

**Interfaces:**
- Produces:
  - `const ReferenceVoltage = 3.3`, `const Resolution = 1024`, `const PressureDividerRatio = 20.0 / 30.0`, `const RailRaw uint16 = 1020`, `const DefaultSlopeMmHgPerVolt = 16.67`, `const DefaultOffsetMmHg = -3.33`
  - `func IsPressureChannel(channel int) bool` — true for 0..2
  - `func SensorVolts(channel int, raw uint16) float64`
  - `func PressureFromRaw(channel int, raw uint16, slope, offset float64) float64` — returns `-1.0` when `IsPressureChannel(channel) && raw >= RailRaw`, otherwise `max(0, SensorVolts*slope+offset)`

- [ ] **Step 1: Write the failing test**

```go
func TestSensorVoltsUndoesDividerOnPressureChannels(t *testing.T)
// channel 0, raw 512 -> (512*3.3/1024)/(20.0/30.0), within 1e-9
func TestSensorVoltsLeavesNonPressureChannelsAlone(t *testing.T)
// channel 3, raw 512 -> 512*3.3/1024
func TestPressureFromRawRailPinnedReturnsMinusOne(t *testing.T)
// channel 0, raw 1020 and raw 1023 -> exactly -1.0   [Review Focus 2]
func TestPressureFromRawClampsAtZero(t *testing.T)
// a raw low enough that slope*volts+offset < 0 -> exactly 0.0
func TestPressureFromRawNonPressureChannelIgnoresRail(t *testing.T)
// channel 3, raw 1023 -> not -1.0
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./hardware/adc/ -v`
Expected: FAIL — `adc` undefined.

- [ ] **Step 3: Implement the conversion functions in `hardware/adc/convert.go`**

Ported from `MCP3008::sensorVolts` and `MCP3008::pressureFromRaw`.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./hardware/adc/ -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add hardware/adc/
git commit -m "feat(adc): MCP3008 voltage and pressure conversion"
```

---

### Task 4: MCP3008 reader, SPI driver and fake

**Files:**
- Create: `hardware/adc/reader.go`, `hardware/adc/fake.go`, `hardware/adc/spidev.go`
- Test: `hardware/adc/reader_test.go`

**Interfaces:**
- Consumes: Task 3's conversion functions.
- Produces:
  - `type Reader interface { ReadRaw(channel int) (uint16, error); ReadPressure(channel int) (float64, error); Close() error }`
  - `func NewFakeReader() *FakeReader`, with `(*FakeReader) SetRaw(channel int, raw uint16)` and `(*FakeReader) SetError(channel int, err error)`
  - `func OpenSPI(device string, speedHz int) (Reader, error)` — `/dev/spidev0.0` at 1000000 Hz by default
  - `const OuterSealChannel = 0`

- [ ] **Step 1: Write the failing test**

```go
func TestFakeReaderReadPressureUsesConversion(t *testing.T)
// SetRaw(0, 512) -> ReadPressure(0) equals PressureFromRaw(0,512,DefaultSlope,DefaultOffset)
func TestFakeReaderErrorPropagates(t *testing.T)
// SetError -> ReadPressure returns that error, and pressure value must not be used by callers
func TestReadPressureRejectsInvalidChannel(t *testing.T)
// channel -1 and channel 8 return an error
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./hardware/adc/ -run TestFakeReader -v`
Expected: FAIL — `FakeReader` undefined.

- [ ] **Step 3: Implement `Reader`, `FakeReader` in `hardware/adc/reader.go` and `hardware/adc/fake.go`**

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./hardware/adc/ -v`
Expected: PASS

- [ ] **Step 5: Implement `OpenSPI` in `hardware/adc/spidev.go`**

MCP3008 single-ended protocol, exactly as `MCP3008::spiTransfer`: transmit three bytes `0x01`, `0x80 | (channel << 4)`, `0x00`; the 10-bit result is the low 2 bits of received byte 1 joined with byte 2. Uses `SPI_IOC_MESSAGE` via `golang.org/x/sys/unix`. Build-tagged `linux`; covered by the hardware checkout in Task 10.

- [ ] **Step 6: Run the build**

Run: `go build ./... && GOOS=linux GOARCH=arm64 go build ./...`
Expected: both succeed.

- [ ] **Step 7: Commit**

```bash
git add hardware/adc/ go.mod go.sum
git commit -m "feat(adc): MCP3008 reader with fake and spidev backend"
```

---

### Task 5: The spec 5.5 safe state

**Files:**
- Create: `hardware/actuator/actuator.go`
- Test: `hardware/actuator/actuator_test.go`

**Interfaces:**
- Consumes: `gpio.Chip`, `gpio.OutputLine` from Task 2.
- Produces:
  - `func New(chip gpio.Chip) (*Actuator, error)` — requests all seventeen output lines listed in Global Constraints, each initialised Low
  - `func (*Actuator) EnterFullVentState() error` — the spec 5.5 sequence
  - `func (*Actuator) Close() error`
  - Pin constants exported as `PinSol1 = 17` … `PinUrethralFault = 4`

- [ ] **Step 1: Write the failing test**

The sequence is ported from `HardwareManager::enterFullVentState` and `ActuatorControl::emergencyStop`. Order is part of the contract — electrical before pneumatic, vents open before vacuum valves close.

```go
func TestEnterFullVentStateFinalPinLevels(t *testing.T)
// after the call, via FakeChip.State():
//   TENS_ENABLE(5)=Low, TENS_PWM(12)=Low, URETHRAL_ENABLE(19)=Low, URETHRAL_PWM(13)=Low
//   PULSER_PWM(15)=Low, PUMP_ENABLE(25)=Low, PUMP_PWM(18)=Low
//   SOL2(27)=High, SOL3(22)=High, SOL5(24)=High    // vents open
//   SOL1(17)=Low,  SOL4(23)=Low                    // vacuum closed
func TestEnterFullVentStateOrdering(t *testing.T)
// in FakeChip.Writes(): TENS_ENABLE before PULSER_PWM; PULSER_PWM before PUMP_ENABLE;
// every vent-open write precedes every vacuum-close write
func TestEnterFullVentStateIsIdempotent(t *testing.T)
// calling it twice leaves the same final levels and returns nil both times
func TestEnterFullVentStateReportsWriteErrorButCompletesSequence(t *testing.T)
// a Set error on SOL2 is returned, AND SOL3/SOL5/SOL1/SOL4 are still driven
```

That last one matters: a single failing line must not abandon the rest of the vent.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./hardware/actuator/ -v`
Expected: FAIL — `actuator` undefined.

- [ ] **Step 3: Implement `New`, `EnterFullVentState`, `Close` in `hardware/actuator/actuator.go`**

`EnterFullVentState` drives, in order: TENS off, urethral off, pulser off, pump off, vents open (SOL2, SOL3, SOL5), vacuum closed (SOL1, SOL4). It accumulates errors with `errors.Join` and always attempts every write.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./hardware/actuator/ -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add hardware/actuator/
git commit -m "feat(actuator): spec 5.5 full-vent safe state"
```

---

### Task 6: Latch state machine

**Files:**
- Create: `estop/latch.go`
- Test: `estop/latch_test.go`

**Interfaces:**
- Consumes: `*actuator.Actuator` via a narrow interface so tests can use a stub.
- Produces:
  - `type Safer interface { EnterFullVentState() error }`
  - `type Reason string` with `ReasonButton Reason = "hardware_button"`, `ReasonOverPressure Reason = "over_pressure"`, `ReasonSensorFault Reason = "sensor_fault"`
  - `func NewLatch(s Safer) *Latch`
  - `func (*Latch) Trigger(r Reason, detail string) error` — idempotent while latched
  - `func (*Latch) Latched() bool`
  - `func (*Latch) Reason() (Reason, string, time.Time)`
  - `func (*Latch) Reset(check func() error) error` — refuses with the check's error if `check` returns non-nil; clears the latch otherwise
  - `func (*Latch) OnTrigger(fn func(Reason, string))` — for logging

- [ ] **Step 1: Write the failing test**

```go
func TestTriggerEntersSafeStateAndLatches(t *testing.T)
func TestTriggerIsIdempotentWhileLatched(t *testing.T)
// second Trigger does NOT call EnterFullVentState again; Latched() still true;
// Reason() still reports the FIRST reason and time   [Review Focus 4]
func TestTriggerConcurrentCallsDoNotDeadlock(t *testing.T)
// 50 goroutines call Trigger; Safer invoked exactly once; test has a timeout  [Review Focus 4]
func TestTriggerReturnsSaferError(t *testing.T)
// EnterFullVentState error is returned AND the latch still latches
func TestResetRefusedWhenCheckFails(t *testing.T)
// Reset(func() error { return errStillHot }) returns errStillHot, Latched() stays true  [Review Focus 5]
func TestResetClearsLatchWhenCheckPasses(t *testing.T)
func TestResetWhenNotLatchedIsAnError(t *testing.T)
```

The "latches even when venting failed" case is deliberate: a failed vent is more reason to stay latched, not less.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./estop/ -v`
Expected: FAIL — `estop` undefined.

- [ ] **Step 3: Implement `Latch` in `estop/latch.go`**

Guarded by a `sync.Mutex`. `EnterFullVentState` is called while holding it, so the idempotence and concurrency guarantees hold.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./estop/ -race -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add estop/latch.go estop/latch_test.go
git commit -m "feat(estop): latch state machine with guarded reset"
```

---

### Task 7: Button watcher

**Files:**
- Create: `estop/button.go`
- Test: `estop/button_test.go`

**Interfaces:**
- Consumes: `gpio.InputLine` from Task 2, `*Latch` from Task 6, `limits.MaxConsecutiveErrors`.
- Produces:
  - `func NewButtonWatcher(line gpio.InputLine, l *Latch, poll time.Duration) *ButtonWatcher`
  - `func (*ButtonWatcher) Run(ctx context.Context) error` — blocks until ctx is done
  - `func (*ButtonWatcher) Errors() int` — consecutive read errors

Poll interval: `limits.MonitoringIntervalMs` is 100 ms, but the button polls faster. Use 20 ms, matching the C++ timer.

- [ ] **Step 1: Write the failing test**

```go
func TestButtonPressTriggersOnRisingEdge(t *testing.T)
// inactive -> active triggers exactly once
func TestButtonHeldDoesNotRetrigger(t *testing.T)
// stays active across many polls; Safer invoked once
func TestButtonReadErrorDoesNotLoseASubsequentPress(t *testing.T)
// read error, then active: the press still triggers   [Review Focus 3]
func TestButtonSustainedReadErrorsTriggerSensorFault(t *testing.T)
// MaxConsecutiveErrors consecutive errors -> Trigger(ReasonSensorFault)  [Review Focus 3]
func TestButtonWatcherStopsOnContextCancel(t *testing.T)
```

A read error must not be recorded as "not pressed", or the next real press looks like no edge at all.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./estop/ -run TestButton -v`
Expected: FAIL — `NewButtonWatcher` undefined.

- [ ] **Step 3: Implement `ButtonWatcher` in `estop/button.go`**

On a read error, leave `lastState` untouched and increment the error count; reset the count on any successful read.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./estop/ -race -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add estop/button.go estop/button_test.go
git commit -m "feat(estop): GPIO 21 button watcher with edge detection"
```

---

### Task 8: Pressure trip monitor

**Files:**
- Create: `estop/pressure.go`
- Test: `estop/pressure_test.go`

**Interfaces:**
- Consumes: `adc.Reader` from Task 4, `*Latch` from Task 6, `limits.EmergencyStopPressureMmHg`, `limits.MaxValidPressure`, `limits.MaxConsecutiveErrors`.
- Produces:
  - `func NewPressureMonitor(r adc.Reader, channel int, l *Latch, rateHz int) *PressureMonitor`
  - `func (*PressureMonitor) Run(ctx context.Context) error`
  - `func (*PressureMonitor) Last() (float64, time.Time)`

Rate: `limits.CriticalPhaseMonitoringRateHz` = 200 Hz.

- [ ] **Step 1: Write the failing test**

```go
func TestPressureAboveLimitTriggers(t *testing.T)
// raw chosen so pressure > 80.0 -> Trigger(ReasonOverPressure)
func TestPressureAtLimitTriggers(t *testing.T)
// exactly 80.0 trips; the constant is a limit, not a target
func TestPressureBelowLimitDoesNotTrigger(t *testing.T)
func TestRailPinnedReadingTriggers(t *testing.T)
// SetRaw(0, 1023) -> PressureFromRaw returns -1.0 -> must Trigger, not read as safe  [Review Focus 2]
func TestPressureAboveMaxValidTriggers(t *testing.T)
// a reading over 200.0 mmHg is a sensor fault, not a pressure reading
func TestSustainedReadErrorsTriggerSensorFault(t *testing.T)
// MaxConsecutiveErrors consecutive errors -> Trigger(ReasonSensorFault)  [Review Focus 1]
func TestSingleReadErrorDoesNotTrigger(t *testing.T)
func TestMonitorStopsOnContextCancel(t *testing.T)
```

The rail-pinned case is the one that would otherwise pass review and kill someone's trust in the device: `-1.0 < 80.0` is "safe" to a naive comparison.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./estop/ -run TestPressure -v`
Expected: FAIL — `NewPressureMonitor` undefined.

- [ ] **Step 3: Implement `PressureMonitor` in `estop/pressure.go`**

Treat a negative reading (rail-pinned) and a reading above `MaxValidPressure` as faults that trip, not as pressures to compare.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./estop/ -race -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add estop/pressure.go estop/pressure_test.go
git commit -m "feat(estop): 80 mmHg pressure trip with fault detection"
```

---

### Task 9: Reset channel

**Files:**
- Create: `estop/reset.go`
- Test: `estop/reset_test.go`

**Interfaces:**
- Consumes: `*Latch`, `gpio.InputLine`, `adc.Reader`.
- Produces:
  - `func ResetConditions(button gpio.InputLine, r adc.Reader, channel int) func() error` — returns an error if the button is still active, if the pressure read fails, or if pressure is still at or above `limits.EmergencyStopPressureMmHg`
  - `func NewResetServer(path string, l *Latch, check func() error) *ResetServer` — a Unix domain socket at `path`, mode 0600; the line `reset\n` attempts a reset and replies `ok\n` or `refused: <reason>\n`
  - `func (*ResetServer) Run(ctx context.Context) error`

Ported from `EmergencyStop::validateResetConditions`, with the "additional safety checks" the C++ left as a comment actually implemented.

- [ ] **Step 1: Write the failing test**

```go
func TestResetConditionsRefuseWhileButtonHeld(t *testing.T)     // [Review Focus 5]
func TestResetConditionsRefuseWhilePressureHigh(t *testing.T)   // [Review Focus 5]
func TestResetConditionsRefuseOnSensorError(t *testing.T)
func TestResetConditionsPassWhenClear(t *testing.T)
func TestResetServerRepliesOkOnSuccess(t *testing.T)
func TestResetServerRepliesRefusedWithReason(t *testing.T)
func TestResetServerSocketModeIs0600(t *testing.T)
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./estop/ -run TestReset -v`
Expected: FAIL — `ResetConditions` undefined.

- [ ] **Step 3: Implement `ResetConditions` and `ResetServer` in `estop/reset.go`**

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./estop/ -race -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add estop/reset.go estop/reset_test.go
git commit -m "feat(estop): reset conditions and local socket reset channel"
```

---

### Task 10: The binary, deployment, and hardware checkout

**Files:**
- Create: `cmd/estop/main.go`, `cmd/estop/estop.service`, `cmd/estop/README.md`
- Modify: `Makefile` — add `build-estop`, `deploy-estop`; delete `build-odroid`, `deploy-odroid`, `run-odroid`
- Test: `cmd/estop/main_test.go`

**Interfaces:**
- Consumes: everything above.
- Produces: an `estop` binary. Flags: `--chip` (default `/dev/gpiochip0`), `--spi` (default `/dev/spidev0.0`), `--socket` (default `/run/estop.sock`), `--simulate` (fakes, for running off-hardware).

- [ ] **Step 1: Write the failing test**

```go
func TestSimulateModeStartsAndStops(t *testing.T)
// run() with --simulate and a cancelled context returns nil within 2s
func TestSimulateModeTriggersOnFakeButton(t *testing.T)
// drive the fake button active; the actuator reaches full-vent levels
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./cmd/estop/ -v`
Expected: FAIL — no such package.

- [ ] **Step 3: Implement `main.go`**

Wires chip, ADC, actuator, latch, button watcher, pressure monitor and reset server; runs the two monitors in an `errgroup`; on SIGTERM enters the full-vent state before exiting. Logs every trigger with reason and timestamp.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./cmd/estop/ -race -v`
Expected: PASS

- [ ] **Step 5: Run the whole suite and cross-compile**

Run: `go test ./... -race && GOOS=linux GOARCH=arm64 go build -o /tmp/estop-arm64 ./cmd/estop && file /tmp/estop-arm64`
Expected: all tests PASS; `file` reports ARM aarch64.

- [ ] **Step 6: Write `estop.service` and the Makefile targets**

systemd unit: `Restart=always`, `RestartSec=1`, `OOMScoreAdjust=-1000`, `Nice=-20`, `After=multi-user.target`. The OOM and nice settings are the software half of the "cannot be starved" requirement; the hardware half is still open (see spec §10a).

- [ ] **Step 7: Commit**

```bash
git add cmd/estop/ Makefile
git commit -m "feat(estop): standalone e-stop binary, systemd unit, Pi 4 build targets"
```

- [ ] **Step 8: Hardware checkout — BLOCKED, do not skip**

This step cannot run until two things are true:

1. The solenoid failsafe wiring question in spec §10a is answered. Until then there is no defined pass criterion for "the Go process dies".
2. The C++ `EmergencyStop` and `ActuatorControl` are disabled in the same deploy. libgpiod line requests are exclusive; two owners is the spec's first anti-goal.

Checks, on the bench, with nothing attached to a body:

- Press the button: all pins reach the Task 5 levels, measured.
- Latch holds: the vent state persists, and a second press changes nothing.
- Reset refused while the button is held; accepted once released.
- Raise pressure past 80 mmHg with the button untouched: it trips.
- `kill -9` the process: record what the solenoids actually do. This is the measurement that answers whether a hardware interlock is required.
- Measure button-press to pins-settled latency. Record the number; the critical-phase budget is 25 ms.

Record the measured numbers in `cmd/estop/README.md`. Do not report this slice as working on the basis of the test suite alone.
