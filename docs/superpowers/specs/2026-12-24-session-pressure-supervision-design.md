# Session Pressure Supervision — Design

**Date:** 2026-12-24
**Status:** approved for planning
**Author:** Morris, with Claude

## Intent

A live session must watch vacuum pressure and stop itself.

Today it does not watch at all. Nothing in `harness/` or `machine/` reads a
pressure sensor; `machine.Open` takes a GPIO chip path and nothing else. The
only thing in the repo that watches pressure is `cmd/estop`, which cannot run
at the same time as a session because it claims every output line exclusively.

So a session drives the pump blind, and the only protection is a physical
button attached to a daemon that is not running while the session is.

## Why now

The Pi's drive arrives after 2027-01-01. This is the last stretch in which
pressure supervision can be built and tested calmly, against fakes, with no
machine waiting. `adc.FakeReader.SetPressure` can drive every rung of the
ladder exactly, which is a better test rig for the decision logic than the
bench will ever be.

The part that genuinely needs hardware — single-process line ownership — is
deliberately left for January.

## Goals

- A session reads pressure continuously while it runs.
- Crossing the warning threshold **backs the pump off** rather than ending
  the scene.
- Pressure that keeps climbing, or climbs fast, **stops the session** and
  vents.
- A sensor that cannot be read is treated as a reason to stop, not as
  permission to continue.
- Every rung is verifiable against `adc.FakeReader`, with no hardware.
- Nothing written here needs rewriting when hardware ownership is merged
  later: the watcher and the ladder are the same code in that design.

## Non-goals

- **Merging hardware ownership.** `cmd/estop` keeps sole ownership of the
  output lines when it runs, and keeps its own pressure trip and latch. A
  session still cannot run alongside it. That merge is the January work.
- **Any IPC.** The session does not ask another process for pressure.
- **Hardware verification.** Nothing here is proven on a sensor.
- **TENS, urethral stimulation, the pulser pin.** Still dark.
- **Changing the e-stop daemon's trip or latch behaviour.**

## Anti-goals

Things that would make this a failure even if it worked:

- **Supervision that depends on a socket, a server or another process.**
  Pressure protection that can be made blind by a dead peer is theatre.
- **A threshold that can be raised mid-session.** It ratchets down only, the
  way `Plan.LimitIntensity` already does.
- **Silent action.** Every back-off and every stop is reported in the result
  and visible in the UI; nothing is clamped quietly.
- **A supervisor that can block a vent.** The `Pulse` defect fixed earlier on
  this branch is the precedent: a lock held across a sleep delayed the one
  operation that must never wait.
- **Treating a rail-pinned reading as a low pressure.** `ReadPressure`
  returns a negative number when the sensor is pinned at the rail. Read
  naively that is "below every threshold", which is exactly backwards.

## Constraints

- Go 1.21, standard library only.
- **The sensor is the binding constraint.** The MCP3008 front end rails at
  about 78.8 mmHg. No threshold above that can ever fire.
- Existing numbers, already in `config/harness.yaml` and clamped on load:

  | Key | Value | Today |
  |---|---|---|
  | `warning_threshold_mmhg` | 60 | **stored, clamped, read by nothing** |
  | `max_pressure_mmhg` | 70 | the configured ceiling |
  | `EmergencyStopPressureMmHg` | 78 | `cmd/estop` only |
  | sensor rail | ~78.8 | hardware |

  `warning_threshold_mmhg` already exists with validation and a settings-page
  field. This design is what finally reads it.
- Pressure channels 0–2 sit behind the divider (`adc.IsPressureChannel`);
  channel 0 is `adc.OuterSealChannel`.
- `monitoring_rate_hz: 20` and `DefaultHysteresisMmHg = 5.0` already exist and
  are reused rather than reinvented.

## Approaches

**A — the session owns the sensor too.** `machine.Open` gains an
`adc.Reader`; a supervisor polls it in-process; the ladder sits in `harness/`
beside duty tracking and acts through the same `execCapped` choke point every
action already passes. `cmd/estop` is unchanged.

**B — `cmd/estop` publishes pressure; the session subscribes over the reset
socket.** One SPI owner, and the socket already exists.

**C — `cmd/estop` becomes the only hardware owner and the session drives
through it.** Hard trip, supervision and actuation in one process.

**Chosen: A.**

B was dropped on reliability, not effort: it puts a Unix socket in the safety
path, so "is the pressure too high" comes to depend on a second process being
alive and answering. A dead socket then forces a choice between supervision
that is theatre and sessions that end on a flake. It also does not work today
— while `cmd/estop` runs it owns every output line, so the session could read
pressure and still not be able to act on it.

C is the better end state and is where this is going. It was not chosen now
because the half of C that A leaves out — line claims and single ownership —
is exactly the half that cannot be validated without the board. Writing it
blind means writing the most delicate part of the system against a mental
model of libgpiod rather than against libgpiod.

A is a strict subset of C: the watcher, the ladder, the thresholds, the state
machine and their tests are in-process and direct in both designs. Only who
opens the device changes. So this week's work is the part of C that does not
need hardware, not a detour around it.

**Known cost of A, stated plainly:** while a session runs, the e-stop daemon
is not running, so the physical button is not armed. That is true of the
repo today and A does not change it. C is what fixes it.

## The ladder

Three rungs, lowest first. Morris chose this shape: back off, then stop, with
a hard stop underneath that a fast climb goes straight to.

**1. Watching** — below `warning_threshold_mmhg` (60). Normal operation.

**2. Backed off** — at or above 60. The supervisor cuts pump duty **to
zero** immediately, without waiting for a model call, and holds. It does not
end the session. Recovery back to Watching requires falling below 60 minus
the existing 5 mmHg hysteresis, i.e. 55, so a reading sitting on the
threshold does not oscillate.

Zero rather than a partial cut, by Morris's decision: at 60 mmHg there is
10 mmHg to the hard rung and 18 to the daemon's, and the cheapest way to
learn whether pressure is falling is to stop adding to it. It also makes the
rung trivially checkable — duty is zero or it is not — where a relative cut
would need a hold period just to discover it was not enough.

**3. Stopping** — any of:
   - pressure at or above `max_pressure_mmhg` (70);
   - pressure still at or above 60 after the configured number of hold
     periods, i.e. backing off did not work;
   - pressure climbing faster than the rate limit, from any rung, including
     straight out of Watching — this is the "fast climb skips the gentleness"
     path;
   - a reading that cannot be trusted (below).

   Stopping goes through `SafeState()`, the same path as a safeword, and ends
   the session. A failed vent tells the user to cut power at the switch
   rather than showing a confirmation the hardware never performed.

The hard rung is at 70, not 78: 78 belongs to the e-stop daemon, and the
sensor rails at 78.8, so a session-level threshold up there would be deciding
on readings taken from a saturated front end.

## Calls made while writing this up

Three gaps a builder would hit immediately, settled here rather than left
open. Each is a judgement, not something Morris asked for:

- **Which channels the session watches.** All pressure channels
  (`adc.IsPressureChannel`, 0–2), as `cmd/estop` already defaults to. The
  worst reading across them governs the rung: the outer seal, the tank and
  the cylinder can all be the one that matters, and taking the maximum means
  no channel can hide behind another.
- **What recovery restores.** Falling back below the hysteresis band returns
  the effective cap to the plan's, so a transient does not quietly degrade
  the rest of the scene. But each back-off also lowers a session ceiling that
  never rises again, mirroring the `Plan.LimitIntensity` ratchet: a session
  that has backed off three times does not get to return to full power.
- **What the user is told on a pressure stop.** The stop reports pressure as
  its reason, with the reading and the threshold, rather than reusing the
  safeword wording. A person who did not say anything deserves to know why
  the machine stopped.

## Unreadable sensors

`adc.Reader.ReadPressure` returns a negative value when the sensor is pinned
at the rail: the reading is a fault, not a pressure. A read error is likewise
a fault.

- **At session start**, in live mode, a faulted or unreadable channel refuses
  to start the session. Starting blind is the thing this design exists to
  end.
- **Mid-session**, a fault goes to Stopping. The machine cannot see, so it
  does not continue.

A tolerance for transient read errors (how many consecutive faults before
Stopping) is a builder call, defaulting to small. One dropped SPI transfer
should not end a scene; a disconnected sensor should.

## Where the code goes

- `harness/pressure.go` — the supervisor and its state machine. Pure logic
  over an `adc.Reader` and a clock, no hardware types beyond the interface,
  so it tests directly against `adc.FakeReader`.
- `harness/session.go` — the session consults the supervisor's current rung
  in `execCapped`, which is already the last gate before hardware and already
  where the intensity ceiling and duty recording live. A supervisor saying
  "backed off" lowers the effective cap; one saying "stopping" refuses the
  action and ends the session.
- `machine/actuator_machine.go` — `Open` gains a reader; a variant
  constructor takes one for tests, mirroring the existing
  `Open`/`OpenWith` pair.
- `cmd/chat/main.go` — `selectExecutor` opens the ADC alongside the GPIO
  chip, and falls back to dry-run with a logged reason if it cannot, exactly
  as it already does for a missing GPIO chip.
- `config/harness.yaml` — the header comment that says
  `warning_threshold_mmhg` "is stored and clamped but not yet read by any
  check" stops being true and must be corrected in the same change.

## Concurrency

The supervisor polls on its own goroutine at `monitoring_rate_hz` and
publishes its rung behind a mutex held only long enough to read or write it.
It never holds a lock across a sleep, a read or a hardware call. A vent must
never wait on the supervisor.

The supervisor acts on the machine directly when it backs off or stops; it
never calls the LLM. A pressure response that needed a model round-trip would
repeat the safeword defect this branch already fixed.

## Verification, and its limit

Against `adc.FakeReader`, every rung driven exactly: the threshold crossing,
the hysteresis band, the hold-and-recover path, the hold-and-fail path, the
fast climb from Watching straight to Stopping, the rail-pinned negative
reading, the read error, the start-up refusal, and the ratchet that will not
let a threshold rise mid-session. Plus a race test that a vent is never
blocked by a polling supervisor.

**What none of it proves:** that the sensor reads what a real chamber is
doing. Every number here is a decision about a conversion that has never been
checked against a gauge. That is bench work, and it joins the open checkout
in `estop-slice0` Task 10 Step 8.

## Left to the builder

- The rate limit for "climbing fast": units, window and default. The existing
  `RapidLeakRateThreshold = 5.0` is per-sample and for leaks, so it is a
  precedent for the shape, not a value to copy.
- How many hold periods before a back-off is judged to have failed, and how
  long one is.
- Consecutive-fault tolerance before a fault becomes a stop.
- How the rung is shown in the UI. It follows the duty figures, which are
  already large and take the signal colour while drawing; the rung should be
  at least as prominent.
