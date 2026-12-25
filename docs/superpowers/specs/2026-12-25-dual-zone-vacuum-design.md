# Dual-Zone Vacuum Control — Design

**Date**: 2026-12-25
**Status**: design, approved by Morris
**Approach**: A — tank as reservoir, both zones pressure-regulated

---

## Intent, and why

The cup is two vacuum zones with opposite jobs.

The **shell** holds you. Its value is that it does not vary: a steady
30–50 mmHg keeps the cup attached, and the anti-detachment monitor exists to
defend that. The **insert** is the toy. It pulses, teases and engorges.

Today the harness can only drive the shell, and only as a single 0..1 pump
duty. The insert's valves are named in the pin map and nothing opens them.
This design makes both zones real, addressable, and independently regulated
in mmHg.

### Why now

Everything downstream is blocked on it. `SetSwellingIndicator()` already
exists in anti-detachment with the comment *"No sensor sets this"* — the
monitor cannot currently tell **you swelling** from **the cup slipping off**,
because both read as the AVL falling. Channel 2 is the sensor that tells
them apart.

---

## The physical constraint that shapes everything

**One pump. One tank. Two zones.**

```
pump --> TANK (ch 1) --+-- SOL1 --> SHELL  (ch 0)   SOL2 vents it
                       |
                       +-- SOL4 --> INSERT (ch 2)   SOL5 vents it
                                                     SOL3 vents the tank
```

You cannot set two pump speeds. What you can do is charge a reservoir and
meter it out. The pump's only job is to keep the tank at a setpoint; the
valves decide where that vacuum goes and how fast.

**Morris's refinement, which is the heart of the design:** the pump only
changes speed when deep vacuum is needed to build the tank in the first
place. In steady running it holds or idles. Pulsing *and* venting are valve
chopping.

This is better than modulating the pump:

- 5–13 Hz on a solenoid, not on a motor — quieter, and the pump is not being
  asked to do something diaphragm pumps are bad at
- zone pressure stops depending on pump speed, so two zones can hold
  different pressures at the same time
- the tank decouples the two zones: a demand on one does not drag the other

---

## Goals

- Both zones addressable, closed-loop, in **mmHg** rather than pump duty
- Shell holds a steady seal while the insert pulses
- All four modes from the cup doc: Hold, Engorge, Pulse, Alternating
- Anti-detachment gets its swelling signal from a real sensor
- The agents cannot loosen the cup

## Non-goals

- Changing the physical hardware or the pin map
- Raising any pressure limit
- TENS or urethral work (separate channels, separate design)
- Calibrating the safety constants — that is a bench session, not code

## Anti-goals (ways this fails even if it runs)

- **An LLM gets a knob that can loosen the cup.** The shell must not be
  agent-addressable as a stimulation target.
- **Pump chatter.** If the tank setpoint is tuned so the pump cycles
  constantly, we have built a noisy machine with a short-lived pump.
- **The vent path gets slower.** Every safety path today is "open the vents".
  Adding regulation must not put logic between a trip and an open valve.
- **mmHg becomes a second way of saying duty.** If the loop does not actually
  close on the sensor, we have renamed the problem.

---

## Constraints

| Constraint | Value | Source |
|---|---|---|
| Stimulation ceiling | **70 mmHg** | `MaxPressureStimulationMmHg` |
| Gentle-mode ceiling | 50 mmHg | `MaxPressureTherapeuticMmHg` |
| Warning | 60 mmHg | `WarningThresholdMmHg` |
| Emergency trip | **78 mmHg** | `EmergencyStopPressureMmHg` |
| Sensor rail | ~78.8 mmHg | 20k/30k divider — nothing above is measurable |
| Seal floor | 10 mmHg | `CriticalSealThresholdMmHg` |
| Anti-detachment loop | 100 Hz / 100 ms response | `AntiDetachmentMonitoringRateHz` |
| Critical-phase loop | 200 Hz / 25 ms | `CriticalPhaseMonitoringRateHz` |
| Valves | normally closed — **power loss vents** | the primary safety mechanism |

**The instrument is the binding constraint, not the tissue.** Every figure
above is capped by a front end that rails at 78.8 mmHg. This hardware can
neither produce nor measure a therapeutic pressure (published floor: 100).
Nobody should "raise the limit" without replacing the divider first.

---

## Approaches considered

**A — Tank as reservoir, both zones regulated (CHOSEN).** Pump holds the
tank; each zone closes its own loop on its own sensor through its own valve.
Gets all four modes and true independence. Costs the most: a tank loop, two
zone loops, mmHg calibration, and a new agent vocabulary.

**B — Shell autonomous, insert agent-driven.** Anti-detachment owns the shell
outright; agents only reach the insert through the existing single scalar.
Smallest change, strongest safety story, three of four modes. Rejected
because it cannot do Alternating and leaves shell pressure inexpressive —
but **its safety idea is kept**, see Zone authority below.

**C — Hardware only, no agent access.** Wire the valves and the sensor,
change nothing else. Not a real alternative: A needs all of it. **Retained
as the first slice.**

---

## The design

### Zone authority — who may command what

This is the safety spine, carried over from approach B.

| Zone | Owner | Agents may |
|---|---|---|
| **Shell** | `AntiDetachmentMonitor` | nothing — not addressable |
| **Insert** | session executor | set target, pulse, vent |
| **Tank** | `TankRegulator` | nothing — not addressable |

The agents get *one* zone. An LLM cannot reach the valve that keeps the cup
on your body, because no action maps to it. This is not a permission check
that could be bypassed; there is simply no vocabulary for it.

The shell is commanded only as a **seal intent** — hold, release — never as
a pressure the model picks.

### Three loops

**Tank regulator.** Holds the tank between a low and high mark by running the
pump. Hysteresis band, not a setpoint, so the pump runs in bursts instead of
chattering. This is the only thing that varies pump duty.

**Zone regulator** (one per zone). Given a target in mmHg, opens its feed
valve in short bursts until the zone sensor reads the target, then closes.
Vents by chopping the vent valve. Never opens feed and vent together.

**Pulse generator.** A waveform on top of a zone regulator's target: 5–13 Hz
by valve chopping, amplitude as a pressure band, e.g. 30–40 mmHg at 8 Hz.

### What the agents say

Today: `set_intensity 0.8`, `pulse 0.8 for 5000ms` — one scalar, no zone.

The vocabulary gains a zone and a unit, and the shell is absent from it:

```
set_pressure   zone=insert  mmhg=40
pulse          zone=insert  low=30 high=40 hz=8 duration_ms=5000
vent           zone=insert
```

Existing single-scalar actions keep working and mean **insert**, mapped
through a duty→mmHg curve. This matters: every cap, ramp limiter, user limit
and safeword path from the chat harness operates on those actions, and none
of that should be rewritten blind. The 0..1 scale stays the user-facing
language; mmHg is what the machine honours.

### Safe state does not change

`SafeState()` already vents all three — SOL2, SOL3, SOL5 — opening every vent
before closing any feed. **No regulator may sit between a trip and that
sequence.** Every loop checks the vent generation it already uses and
abandons its correction, exactly as `Pulse` does today.

---

## Slices

**1 — Hardware surface.** `SetInnerVacuumValve`/`SetInnerVentValve`, name
`TankChannel = 1` and `InnerChannel = 2`, feed `SetSwellingIndicator` from
channel 2. Bench-testable against `adc.FakeReader`, no behaviour change.
*Pays for itself alone: anti-detachment can finally tell swelling from slip.*

**2 — Tank regulator.** Hysteresis band, pump bursts, tank never below the
deepest zone target.

**3 — Zone regulator.** Closed loop on a sensor, feed/vent interlock, a
duty→mmHg curve measured on the bench.

**4 — Pulse generator.** Valve chopping at 5–13 Hz.

**5 — Agent vocabulary.** Zone-aware actions; existing actions alias to
insert; shell unreachable.

**6 — Modes.** Hold, Engorge, Pulse, Alternating as named presets.

Slices 1–4 are verifiable entirely against `FakeReader` with no hardware.
Slice 3's curve, and every constant in the Constraints table, need the Pi
bench session.

---

## Left to the builder

- Tank hysteresis band — depends on tank volume and pump rate, measured
- Valve burst length — depends on valve response (<100 ms typical) and zone
  volume (shell 330.2 cm³, insert 16.0–30.2 cm³; the shell is ~15x the
  insert, so they will not share timings)
- Whether the zone loop is proportional or bang-bang with hysteresis. Start
  bang-bang: it is easier to prove safe and the valves are binary anyway.
- Pulse waveform shape beyond square

## Open question, deliberately unanswered

**What is 0.80 intensity in mmHg?** Nothing maps duty to pressure today. The
chat harness ran at 0.80 all evening and neither Morris nor I can say what
that was. Slice 3 produces the curve; until then the agent-facing 0..1 scale
is uncalibrated, and that is a known gap, not an oversight.
