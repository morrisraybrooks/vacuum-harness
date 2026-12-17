# Go Vacuum Controller — Hardware Port Design

Date: 2026-12-17
Status: Draft for approval
Repo: /home/morris/vacuum-harness
Reference implementation: /home/morris/apps (C++/Qt)

---

## 1. Intent and why

The Go harness at `/home/morris/vacuum-harness` is not a dashboard for the
C++ controller. It is its **successor**. When this work is finished, Go runs
the pumps, reads the sensors, owns the emergency stop, and paints the
front-panel touchscreen. The C++ tree at `/home/morris/apps` is retired.

The reason to do it: the C++ system is three languages' worth of machinery
(C++, Qt widgets, QML/shell glue) spread over ~54,000 lines. The Go agent
port already demonstrated that this code ports well and ends up smaller and
clearer. Collapsing to one language and one process removes a permanent
maintenance tax.

### Where things actually stand

| Layer | C++ lines | Go today |
|---|---|---|
| Agents | 16,725 | 16,247 — **done** |
| Hardware / pneumatics / control / patterns / safety | 17,780 | 0 |
| Qt GUI | 19,802 | one HTML page |

The agent port is complete and in several cases more thorough than its C++
counterpart (GameDirector 2,288 vs 1,531; ArousalAnalyst 2,137 vs 984).
Everything that touches the physical world is unwritten.

---

## 2. Goals

1. Go owns all hardware I/O on the Pi: GPIO, SPI/ADC, PWM.
2. The front-panel touchscreen runs a browser in kiosk mode, served by Go.
3. The emergency stop is independent of everything else and never regresses.
4. Every slice is shippable: the machine works at the end of each one.
5. The hardware layer is testable with no hardware attached.

## 3. Non-goals

- Porting the Qt GUI widget-for-widget. The browser UI is a fresh design that
  matches the existing *behaviour*, not the existing code.
- Changing any safety threshold, pin assignment, or control algorithm during
  the port. This is a translation, not a redesign. Tuning comes after.
- ODROID support. The Makefile's `build-odroid`, `deploy-odroid` and
  `run-odroid` targets are leftovers; the ODROID runs the Furrion stereo and
  has nothing to do with this. They get deleted.
- Multi-user / network control (`src/network/MultiUserController.cpp`).
  Out of scope for this port.

## 4. Anti-goals

Things that would make this a failure even if the code works:

- **Two processes owning a GPIO line.** libgpiod line requests are exclusive.
  A half-migrated state where C++ and Go both think they drive the pump is
  worse than either system alone.
- **An emergency stop that depends on the UI, the web server, the agents, or
  the Go garbage collector being healthy.** If the E-stop can be starved, the
  port has failed regardless of test results.
- **A big-bang cutover.** No step in this plan may require the whole system to
  switch at once.
- **Silent threshold drift.** If any constant in `SafetyConstants.h` ends up
  different in Go, that is a bug, not an improvement.

---

## 5. Constraints

### Hardware facts, carried over verbatim

Pin map (BCM numbering, from `ActuatorControl.h` and `HardwareManager.h`):

| Pin | Function |
|---|---|
| 17 | SOL1 — outer chamber (AVL) vacuum valve |
| 27 | SOL2 — outer chamber vent valve |
| 22 | SOL3 — tank vent valve |
| 23 | SOL4 — clitoral cylinder vacuum valve |
| 24 | SOL5 — clitoral cylinder vent valve |
| 25 | Pump enable (L293D) |
| 18 | Pump PWM (hardware PWM) |
| 15 | Pulser PWM (**software PWM**; this is UART RX — the serial console must stay disabled) |
| 21 | Emergency stop button (input, active-low, pull-up) |
| 5 / 6 / 12 / 16 | TENS enable / phase / amplitude PWM / fault |
| 19 / 20 / 13 / 4 | Urethral enable / phase / amplitude PWM / fault |

Sensors arrive over SPI through an MCP3008; channel 0 is the outer V-seal
chamber (`SensorInterface.h`).

### Safety constants (`SafetyConstants.h`) — ported unchanged

- Max stimulation pressure 75 mmHg; therapeutic 50 mmHg
- Warning threshold 60 mmHg; **emergency stop at 80 mmHg**
- Tissue damage risk 150 mmHg; valid range 0–200 mmHg
- Detachment threshold 50 mmHg, hysteresis 5 mmHg
- Min seal 10 mmHg; critical seal threshold 10 mmHg
- Reseal: max 3 attempts, 2000 ms each, base power 0.3, +0.2 per attempt,
  cap 0.95, 500 ms cooldown
- Critical phase: 25 ms response, 200 Hz monitoring, max 30% vacuum increase
- Anti-detachment: 100 Hz monitoring, 100 ms response
- Sensor timeout 1000 ms; max 3 consecutive errors

### Timing

The tightest real-time requirement is the critical-phase monitor at **200 Hz
with a 25 ms response budget**. Anti-detachment runs at 100 Hz. These are
comfortably within Go's reach on a Pi, but they are not free — see §8.

### Environment

- Target: Raspberry Pi with the touchscreen on the front of the controller.
- `camper-brain` / SAM is hand-start only and is not a dependency here.
- Cross-compile from this machine: `GOOS=linux GOARCH=arm64`.

---

## 6. Approaches considered

### The UI question

**A — Keep Qt, Go underneath.** Qt GUI survives, talks to Go over local
HTTP/WebSocket. Keeps 19,802 working lines; costs a permanent second language.

**B — Browser kiosk.** Go serves the UI; Chromium full-screen on the Pi.
One language, one process. CSS makes the big-text, big-gauge requirement far
easier than Qt widgets do, and the same UI works from a phone. Costs a UI
rewrite, ~200 MB of RAM, and a blank panel if the browser dies.

**C — Web UI in a native shell.** Kiosk benefits, fewer failure modes, one
more moving part.

**Chosen: B.** Decided in conversation. The hard rule attached to it: the
emergency stop never depends on the screen.

### The sequencing question

**A — Bottom-up, hardware first.** Port every driver, then control, then one
big cutover. Rejected: months before anything runs, and a single enormous
switchover on a machine that touches a body.

**B — Strangler, side by side.** Go and C++ both live on the Pi; Go takes
subsystems one at a time. Rejected as the primary strategy: it requires
throwaway IPC, and it walks straight into the "two owners of one GPIO line"
anti-goal.

**C — Vertical slices through the existing seam.** One complete path at a
time — sensors to controller to pattern to screen — all Go, proven against a
fake plant first, then on hardware.

**Chosen: C.** The deciding fact: `IPneumaticHardware` is a six-method
interface (`legMmHg`, `tankMmHg`, `clitMmHg`, `setPump`, `setValve`,
`setPulserDuty`). That is the entire physical surface for pneumatics, the
seam is already drawn in the C++ code, and `tests/pneumatics/FakePlant.h`
plus `HardwareManager`'s SIMULATION mode mean most of this develops and
tests on a laptop with nothing plugged in.

---

## 7. Slice order

Agreed in conversation.

### Slice 0 — E-stop, plus the hardware it needs

**Corrected 2026-12-17 after builder review.** The first draft said this
binary would "own GPIO 21 and nothing else". That was wrong. Verified in the
C++ source: `EmergencyStop::performEmergencyShutdown()` calls
`HardwareManager::emergencyStop()` -> `enterSealMaintainedSafeState()` ->
`enterFullVentState()`, which stops TENS first (electrical safety before
valves), then drives SOL1-SOL5, the pump and the pulser through
`ActuatorControl`. The 80 mmHg trip additionally needs MCP3008 reads over SPI.

A button watcher that cannot actuate anything is not an emergency stop.

**Scope of Slice 0:**

- E-stop button watcher: GPIO 21, input, active-low, pull-up, per
  `EmergencyStop.cpp`
- `ActuatorControl` equivalent in Go: SOL1-SOL5 (17, 27, 22, 23, 24), pump
  enable (25), pump PWM (18), pulser (15)
- `MCP3008` + `SensorInterface` enough to serve the 80 mmHg pressure trip
- TENS kill path: pins 5/6/12/16 and 19/20/13/4 driven to a safe state.
  Full `TENSController` behaviour stays in Slice 5; **killing it does not.**
- The full stop from spec 5.5: pulser off, feeds closed, vents open, pump off,
  tank vent open, TENS off, latched until explicit reset
- Go `FakePlant`, ported from `tests/pneumatics/FakePlant.h`

Go owns every output pin from this slice onward. C++ keeps the logic above and
reaches hardware through a thin shim until later slices retire it. This
preserves the property that matters -- one owner per GPIO line -- and drops the
pretence that Slice 0 is a week of work.

**Overlap hazard:** the C++ `EmergencyStop` and `ActuatorControl` must be
disabled in the same deploy step that enables the Go binary. libgpiod v2 line
requests are exclusive per line. Rollback is reverting that one deploy.

**Target: Raspberry Pi 4.** See `docs/PI4_SETUP.md` in the C++ tree.

### Slice 1 — Pneumatics

Go implementation of `IPneumaticHardware` against `go-gpiocdev` and the
MCP3008 over SPI, plus a Go `FakePlant` ported from the test fixture. Then
`PneumaticController`, `ChamberRegulator`, `TankLogic`, `SealWatch`,
`HandPulser`, `PulserDrive`, `PulserCalibration`.

Verified against the fake plant before anything is plugged in.

### Slice 2 — Sensors

`MCP3008`, `SensorInterface`, `FluidSensor`, `MotionSensor`,
`CameraMotionSensor`, `HeartRateSensor`. This is also where the agents stop
running blind — `SafetyGuardian.SetHardwareCallbacks` finally gets called,
and the dashboard starts showing real movement.

### Slice 3 — Patterns and control

`PatternEngine`, `PatternDefinitions`, `PatternValidator`,
`PatternTemplateManager`, then `OrgasmControlAlgorithm` (2,104 lines, the
closed loop) and `CalibrationManager`.

### Slice 4 — Touchscreen UI

The browser kiosk. Go serves it; Chromium runs full-screen on the Pi.
Behaviour matches the existing Qt screens: `PressureMonitor`, `ArousalMonitor`,
`FluidMonitor`, `MotionMonitor`, `PatternSelector`, `CustomPatternEditor`,
`CalibrationInterface`, `SafetyActionsPanel`, `AdminPanel`, `PrivilegePanel`.

Carries forward the accessibility work already in `HIGH_RESOLUTION_UI_IMPROVEMENTS.md`:
1.8x base scaling, 800px minimum card width, touch targets above medical
device standards. Big pictures and big text, not text lists.

### Slice 5 — Retire the C++ tree

Remaining pieces (`TENSController`, `ClitoralOscillator`, `ConsentManager`,
`ActuatorControl` remainder), then the C++ app stops being deployed.

---

## 8. Engineering decisions made here

These are my calls, not things decided in conversation. Flagging them so they
can be overridden.

**GPIO library: `go-gpiocdev`.** Pure Go, character-device v2 — matches the
libgpiod v2 migration already done in C++. No cgo, so cross-compiling stays a
one-liner. (`periph.io` was the alternative; its v2 character-device support
is less direct.)

**Software PWM on pin 15 needs care.** `SoftwarePwm.cpp` is 57 lines of C++
bit-banging. A naive Go port will jitter: the Go scheduler and GC are not
real-time. Mitigation, in preference order: use a hardware PWM channel if one
can be freed; failing that, run the pulser loop on a locked OS thread
(`runtime.LockOSThread`) with `SCHED_FIFO` priority and a dedicated P. This
needs measurement on the actual Pi before Slice 1 is called done — jitter
budget to be established by experiment, not assumption.

**The two broken entry points get merged.** Right now `cmd/server/main.go`
has the seven real agents but no knowledge graph, and `main.go` has the SQLite
graph and `/api/knowledge` but only a stub agent plus a TODO list. Neither is
whole. One entry point, with both. This happens early since everything else
builds on it.

**The API gains write endpoints.** The orchestrator already implements
`StartAgent`, `StopAgent`, `PauseAll`, `ResumeAll`, `GetStatus`, and the bus
has `GetStats` — none are exposed. The UI needs them. A WebSocket for live
telemetry replaces the dashboard's 2-second polling; the README already
claims this exists.

**`SystemMonitorAgent` gets written.** 623 lines in C++, absent in Go.

**README gets corrected.** It currently lists six shipped agents as "Planned".

**Safety constants become one Go file** mirroring `SafetyConstants.h`, with a
test that fails if any value drifts from the C++ original. Cheap insurance
against the anti-goal.

---

## 9. Testing

- Every control-layer package tests against the Go `FakePlant`, off-hardware.
- Safety thresholds get a golden test pinned to the C++ values.
- Timing claims (200 Hz monitor, 25 ms response, PWM jitter) are measured on
  the Pi and the numbers recorded. Not asserted from theory.
- Each slice has a hardware checkout on the bench before it is called done.
- Nothing is reported as working on the basis of it compiling.

## 10. Left to the builder

- Internal package layout under `hardware/`, `pneumatics/`, `patterns/`.
- Wire format for the WebSocket telemetry stream.
- Whether `FakePlant` lives in a testing package or alongside the real driver.
- Concrete visual design of the touchscreen screens, within the accessibility
  constraints in §7 Slice 4.
- Build and deploy mechanics for the Pi beyond the existing Makefile targets.

## 10a. Decisions recorded 2026-12-17

Settled as my call, open to override:

- **E-stop reset channel:** physical button combination plus a local CLI. No
  dependency on the web server, UI or database.
- **SPI arbitration:** exactly one process owns the bus and serves readings to
  any other. Never two readers on one MCP3008.
- **Knowledge graph:** the existing SQLite schema survives the
  `main.go` / `cmd/server/main.go` merge. No fresh schema.

Still unanswered and genuinely blocking at the points named:

1. ~~**Solenoid failsafe wiring.**~~ **ANSWERED 2026-12-17 by Morris: the
   solenoids vent when they lose power.**

   This is the strongest possible answer and it settles the anti-goal. A
   userspace Go process cannot guarantee it is never starved; it does not have
   to. Process death, kernel stall, power loss and a released libgpiod line all
   converge on the same physical outcome: the chambers vent. The "cannot be
   starved" requirement is met by the wiring, not by software, which is where
   that requirement belongs.

   **No hardware interlock is needed for the vent path.** The relay-in-series
   and SoC-watchdog options are dropped from scope.

   **One question this opens, now the sharpest risk in Slice 0 (see Open risks
   5):** if the valves vent when de-energised, the vent valves are open when
   unpowered. The ported code drives SOL2/SOL3/SOL5 **High** to open the vents
   and SOL1/SOL4 **Low** to close the feeds, following the C++ verbatim. That
   is only correct if driving a line High *energises* the solenoid. If the
   driver stage is active-low -- common with ULN2003 and opto-isolated relay
   boards -- then every level in the vent sequence is inverted, and the
   emergency stop would seal the chambers at pressure instead of venting them.
   Nothing in `/home/morris/apps` records which it is: searched the C++,
   `docs/`, and `hardware/pcb/`.

   The bench test answers it directly and cheaply, with nothing attached to a
   body: `kill -9` the process and watch the valves, then drive one line High
   and watch again.
2. **Is editing the C++ tree permitted** during the port, for the GPIO handover
   and any line-request split, or is it strictly read-only reference?
3. **Can Slice 2 ship without camera motion detection?** `CameraManager` and
   `CameraMotionSensor` are 1,289 Qt-multimedia-bound lines with no identified
   Go path.
4. **Must `ConsentManager` land before Slice 3?** Slice 3 brings up
   `PatternEngine` and `OrgasmControlAlgorithm` -- the loop that escalates
   stimulation. If consent gating is a precondition for running patterns on a
   body, it belongs before Slice 3, not in Slice 5.

## 11. Open risks

1. **GPIO 21 handover** (Slice 0). Mitigated by doing it first, in isolation,
   with an easy rollback.
2. **Software PWM jitter** (§8). Unknown until measured. Could force a
   hardware PWM reallocation or a small C shim.
3. **Camera stack.** `CameraManager` (503) and `CameraMotionSensor` (786)
   depend on Qt multimedia. The Go replacement path is not yet identified.
   Deferred to Slice 2 and may need its own design.
4. **Browser crash blanks the panel** (Slice 4). Needs a supervisor that
   restarts Chromium. The E-stop is unaffected by design.
5. **Drive polarity of the solenoid lines** (Slice 0). The vent sequence copies
   the C++ levels exactly, which is right if High energises. If the driver
   stage inverts, the emergency stop seals the chambers instead of venting
   them -- the worst available inversion. Not recorded anywhere in the C++
   tree. Resolved by measurement at the bench, before the e-stop is trusted.
   Until then Slice 0 is written and unit-tested, not proven.
