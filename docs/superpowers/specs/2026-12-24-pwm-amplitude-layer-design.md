# PWM amplitude layer — design

Date: 2026-12-24
Status: approved (Morris, 2026-12-24)

## Intent and why

`harness.Machine.SetIntensity` has never done anything. Every stimulation
method returns `ErrNotImplemented`, so the Planner can agree an intensity
with the user, the Operator can emit it, the scoreboard can score it — and
no pin moves. This layer makes pump amplitude real, so an intensity the
agents negotiate becomes actual vacuum.

## Goals

- `SetIntensity(0..1)` sets pump duty cycle on real hardware.
- `Pulse(intensity, d)` holds a duty for `d`, then restores the previous one.
- Testable with no hardware present, as the rest of the repo is.
- A missing or unconfigured PWM peripheral fails `Open()` so the process
  falls back to dry-run, never a half-live machine.

## Non-goals

- TENS and urethral amplitude. Both stay dark: pins unclaimed-as-PWM,
  methods keep returning `ErrNotImplemented`. (Morris, 2026-12-24.)
- The dedicated pulser channel (pin 15, software PWM on UART RX). `Pulse`
  works the pump instead.
- Closed-loop pressure control off the ADC. Open-loop duty only.
- Re-inserting the SafetyGuardian into the chat path.

## Anti-goals

Things that would make this a failure even if `SetIntensity` worked:

- **A safe state that depends on the PWM peripheral behaving.** Venting must
  stay guaranteed by plain GPIO.
- **Silently weakening the vent assertions** in `hardware/actuator` tests to
  make new code pass.
- **A dev machine that reports live.** No stubbing sysfs into looking present.

## Constraints

- Pin 18 is the Pi's PWM0 and was chosen as hardware PWM in the original
  `ActuatorControl.h`. Under sysfs it belongs to the PWM peripheral, so the
  actuator can no longer claim it as a GPIO line — libgpiod requests are
  exclusive and one owner per line is this repo's first safety rule.
- `ventOnce()` currently does `set(PinPumpPWM, gpio.Low)` through
  `a.lines[18]`. Once 18 is not claimed, that call records
  "pin 18 not claimed", which fails the vent, retries three times, and fails
  `Open()`. The vent path has to change in the same commit.
- Requires `dtoverlay=pwm` in `/boot/config.txt`. Pi-only: `pwmchip0` and BCM
  numbering do not carry to the ODROID ARM64 target the README documents.
- `go-gpiocdev` has no PWM support. Nothing in the repo generates a duty cycle.
- Cannot be tested on real pins here. No hardware on this machine.

## What makes this safe

The L293D **enable** pin (25) stays an ordinary GPIO line, and `ventOnce()`
keeps driving it Low. Enable low means the driver's outputs are off
regardless of what duty the PWM peripheral is producing. So moving pin 18 to
sysfs does not weaken the safe state: the authoritative cut-off is still a
plain GPIO write on a line the actuator owns exclusively, and it stays first
in the vent sequence relative to the pump.

The vent gains a second, belt-and-braces step: duty to 0 on the PWM channel.
It is ordered *after* enable-low and its failure is recorded but must not be
what decides whether the vent succeeded — an unreachable sysfs file must not
be able to report a failed vent when the enable line went low correctly.

## Approaches

Considered three; one was dropped before reaching Morris.

**Dropped — pigpio daemon.** Pulls in a C daemon and CGO, which fights the
existing clean cross-compile to ARM7 and ARM64.

**B — software PWM over the already-claimed GPIO line.** A goroutine toggles
pin 18 at a few hundred Hz. No device-tree change, vent path untouched,
portable to the ODROID. Trades a few percent of duty jitter from the Go
scheduler and GC, and a busy thread. This was the recommendation.

**A — hardware PWM via sysfs. Chosen (Morris, 2026-12-24),** against the
recommendation and with the vent-path cost stated. Steady duty, no CPU cost,
and uses the pin the hardware designer picked for it. Accepts the device-tree
requirement, the Pi-only scope, and editing the safe path.

## Design

### `hardware/gpio` — a new primitive

```go
// PWMLine is a claimed PWM channel. Duty is 0..1.
type PWMLine interface {
    SetDuty(fraction float64) error  // clamped to 0..1
    Duty() float64
    Close() error                     // duty 0, then release
}
```

Two implementations, matching the existing `gpiocdev.go` / `fake.go` split:

- `SysfsPWM` — `/sys/class/pwm/pwmchip<N>/pwm<M>`: export, set `period`,
  `duty_cycle`, `polarity`, `enable`. `SetDuty` writes
  `duty_cycle = round(fraction * period)`. Opening fails loudly when the
  chip directory is absent, which is how a dev machine falls back to dry-run.
- `FakePWM` — records duty for tests, mirrors the fake chip's behaviour of
  refusing a second claim of the same channel.

Open is separate from `gpio.Chip`: a PWM channel is not a GPIO line and must
not be handed out by `RequestOutput`.

### `hardware/actuator` — pin 18 leaves the claim list

- Remove `PinPumpPWM` from `outputPins`. The constant stays, documented as
  owned by the PWM peripheral. `OutputPins()` therefore no longer lists it.
- `Actuator` gains an optional `pump PWMLine`, nil when none was supplied.
- New `SetPumpDuty(fraction float64) error` — errors when no PWM line is set.
- `ventOnce()`: replace `set(PinPumpPWM, gpio.Low)` with, in order,
  enable-low (unchanged, authoritative) then a best-effort `pump.SetDuty(0)`
  whose error is logged and joined but, per the safety note above, does not
  by itself fail the vent.

### Pump enable (decided 2026-12-24, after design review)

The review caught that the layer as first specified would ship inert:
nothing in the repo ever sets `PinPumpEnable` High — the only `gpio.High`
writes in `hardware/actuator` are the three vent solenoids. Enable Low
means the L293D outputs are off whatever duty the peripheral produces,
which is this design's own safety argument, so duty alone moves no air.

**Decision (Morris):** `SetPumpDuty` raises enable itself, and a duty of 0
drops it again.

The ordering is deliberately asymmetric — **energize last, de-energize
first**:

- Raising (`fraction > 0`): set duty on the PWM channel **first**, then
  drive enable High. Enabling before the duty is written would run the
  pump briefly at whatever duty the channel was left at.
- Dropping (`fraction == 0`): drive enable Low **first**, then set duty 0.
  Enable-low is the authoritative cut, so it goes first and its error is
  the one that counts.

A vent needs no new rule: `ventOnce()` already drives enable Low, so any
vent overrides whatever `SetPumpDuty` last did, and it keeps doing so
first in the sequence.

This does put "energize the pump" into `hardware/actuator`, which until
now could only de-energize. `SetPumpDuty` is the only method that raises
enable; nothing else in the package may.

### `cmd/estop` — claims the channel too (decided 2026-12-24)

`cmd/estop/main.go:126` calls `actuator.New(s.chip)` and claims every
output pin, 18 included. Its own doc comment is the contract:

> It runs alone, by design. … It owns every output line on the
> controller … libgpiod line requests are exclusive, so nothing else may
> claim those lines while this is running

**Decision (Morris):** estop claims the PWM channel as well, and zeroes
duty when the latch trips.

The objection considered and rejected — "two processes writing
`duty_cycle` breaks the one-owner rule" — does not hold here. estop
claims pin 25 exclusively, so while estop runs `machine.Open` in
`cmd/chat` fails and chat falls back to dry-run. The two can never own
the actuator at once, so estop holding the channel prevents a second
writer rather than creating one. Leaving the channel unclaimed would make
pin 18 the single line escaping the exclusivity the rest of the repo
rests on, and it is the line that sets pump power.

**Where the guarantee actually lives.** sysfs cannot enforce ownership the
way libgpiod does, so estop's claim on the PWM channel is advisory. The
real cut-off remains enable-low: kernel-enforced, exclusive, and first in
the vent sequence. Duty-zero is best-effort reinforcement on top of it,
never the thing being relied on. Any code or test that inverts that
priority is wrong.

**Consequence worth recording:** because estop owns every line, estop and
live chat are mutually exclusive — if estop is up, chat runs dry. So
`estop.PressureMonitor` is not a backstop running alongside a live
session; there is no pressure supervision during live play. This follows
from Morris's standing decision to defer safety and is recorded here as a
fact, not reopened as a question.

### `machine` — wiring

`Open()` claims the PWM channel alongside the chip, passes it to the
actuator, and fails if either is unavailable. `SetIntensity` becomes
`act.SetPumpDuty(level)`, which now carries the enable pin with it. `Pulse` reads current duty, sets `intensity`,
sleeps `d`, restores. `Tens`, `SetPattern`, `Speak` keep returning
`ErrNotImplemented`.

### Tests

- `FakePWM` unit tests: clamping, double-claim refusal, close-zeroes-duty.
- Actuator: vent drives enable Low **and** duty to 0; vent still succeeds
  when the PWM line errors, provided enable went low; `OutputPins()` no
  longer contains 18.
- The two existing assertions that pin 18 is driven Low
  (`actuator_test.go:44`, and the `OutputPins()` loop at `:161`) are replaced,
  not deleted — the duty-zero assertion takes over what they were protecting.
  The pulser-before-pump ordering check at `:85` stays.
- Machine: `SetIntensity` → duty, `Pulse` restores, against `FakePWM`.

## Left to the builder

- `pwmchip`/channel numbers and PWM period: configurable, with Pi PWM0
  defaults. Period is a hardware characteristic of the pump driver; pick a
  sane default and make it settable rather than guessing authoritatively.
- Whether sysfs export needs a retry for the udev permissions race.

## Verification plan

`go build ./...` and `go test ./...` must pass, with the new fake-backed
tests. The **sysfs path cannot be verified here** — no hardware, no
`pwmchip0`. That limitation gets stated in the commit, in the PR, and in the
package doc, the same way the existing untested GPIO path is.
