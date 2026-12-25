# Vacuum Preset Pattern System — Implementation Plan

**Status:** planning. Nothing here is built yet.
**Device:** A-Contour two-part vacuum cup, v7 — horseshoe shell + interchangeable clitoral insert.
**Revised:** 2026-12-25

---

## The device, stated once

Two sealed spaces that do different jobs. Everything in this plan follows
from the difference between them.

### The shell — the outer horseshoe

Seals on the labia majora. **This is the part that holds the machine on
your body.** 330.2 cm³ of air: large, slow to move.

```
feed SOL1 (BCM 17)    vent SOL2 (BCM 27)    sensor MCP3008 ch0
operating 30–50 mmHg steady    hard cap 75    emergency trip 80
```

Its pressure is not a sensation control. It is the grip.

### The insert — the clitoral cylinder

Drops into a 25.4 mm bore in the shell. Two kinds: Chamber (corona,
30.2 cm³ interior) or Cylinder (plain, 16 cm³).

```
feed SOL4 (BCM 23)    vent SOL5 (BCM 24)    sensor MCP3008 ch2
operating 0–75 mmHg    steady, or pulsed 5–13 Hz
```

Ten to twenty times smaller than the shell. That is why it can be pulsed
at all: a valve click moves a small volume fast. The same timings on the
shell would do almost nothing.

**Patterns play on the insert. The shell is set and held.**

### The tank — the stored vacuum

One pump charges one tank. Both zones draw from it through their own
valves; the pump never feeds a chamber directly.

```
pump BCM 25 enable / BCM 18 PWM    vent SOL3 (BCM 22)    sensor ch1
charge duty 0.7    band clamped to 70 mmHg at construction
```

**Why a tank at all.** A valve can open in milliseconds; a pump cannot
spin up in milliseconds. Pulsing at 8 Hz is only possible because the
vacuum is already made and waiting. The pump's job is slow and steady;
the valves' job is fast.

**Why the band is clamped.** A charged tank is stored energy behind a
valve. `NewTankRegulator` clamps its high mark to
`limits.MaxPressureStimulationMmHg`, so that a stuck zone valve can only
ever equalise to a pressure that zone was already allowed to see. The
tank cannot hold a surprise.

**It drains.** A hard pulse train on the insert pulls the tank down faster
than a 0.7-duty pump refills it. This is the constraint the agents have to
plan around, and it is the reason the tank appears in this document at
all.

### The open channel

The gap between the horseshoe's legs has no plastic over it. Urethra and
vaginal opening stay uncovered. Fluid drains. Nothing in this plan may
close it.

---

## Who owns what

This is the spine of the design. Breaking it is how someone gets hurt.

| Zone | Owned by | May the Operator drive it? |
|---|---|---|
| Shell | The anti-detachment monitor, and you | **No** |
| Insert | The Operator, within the session cap | Yes |
| Tank | The tank regulator | No — but they read it and pace to it |

**Why the shell is not the Operator's.** It is the seal. An Operator that
can lower the shell can detach the cup mid-session, and an Operator that
can raise it can tighten a seal onto tissue that is already swollen.
`harness/zoneaction.go` therefore has no `ZoneShell` constant at all —
`ZoneFor` refuses `shell`, `outer`, `outer_chamber`, `avl` and `tank` by
name, with a reason. The agents cannot address the shell because the
vocabulary does not contain it.

**Claude's call, needs confirming:** the agents are taught both zones and
can *read* both, but only the insert is theirs to drive. "Handle the
two-part cup" is read as understand-and-reason-about, not steer. If the
intent was that the Operator may also set the shell, this table changes
and so does `zoneaction.go`.

---

## The agents must be taught the cup

New requirement, and the reason for this revision. The Planner, Operator
and Monitor prompts currently describe one undifferentiated intensity
dial. They must instead carry:

1. **There are two chambers, and they are not alike.** The shell holds the
   cup on. The insert is the sensation. Sizes and why pulsing only works
   on the small one.
2. **Anti-detachment owns the outer cup and keeps it attached.** A rising
   shell reading means the seal is working loose and the monitor will
   answer it. The Operator does not interpret the shell, does not ask for
   shell changes, and does not treat a shell event as part of the scene.
3. **The insert is theirs, to the session cap.** Steady or 5–13 Hz. Below
   5 Hz is not a frequency the valves can make — it is dwell, and it is a
   different mode.
4. **There is a tank, it is finite, and it has to be paced.** The vacuum
   is made in advance and stored; the valves spend it. A hard pulse train
   on the insert drains the tank faster than the pump refills it, so a
   plan that asks for sustained deep vacuum cannot always be honoured.
   The agents read the tank and pace around it: that is what "monitor"
   means here. They can also **ask** for a deeper charge before a phase
   that will need it, and they can see whether they got it.
5. **Removal is vent-both-then-wait.** The corona insert has a deliberate
   4 mm undercut per side; under vacuum it is hooked on. Both chambers
   read zero before anything moves. The Operator never narrates pulling
   the cup off as part of a scene.

Written as prompt text, this is also a safety surface: tonight's six
defects were all the model's goodwill standing in for a code guarantee.
Teaching the agents the cup does not replace `zoneaction.go` refusing the
shell. It is the second layer, not the first.

### Topping the tank off: watched by the agents, done by the code

**Claude's call, and the one place this plan pushes back.** The agents
monitor the tank and plan around it. They do not keep it topped off.
`safety/tank.go` already does that, on a hysteresis band, every tick,
whether or not a model is paying attention — and a failed sensor read
stops the pump rather than guessing.

Handing the refill itself to an agent would put a pump duty cycle behind a
language model's attention span. That is the exact shape of all six
defects found tonight: a code guarantee replaced by the model's goodwill.
A forgotten refill is a session that quietly stops working; a forgotten
*stop* is a pump that runs on.

So the split is:

| | Who |
|---|---|
| Keep the tank inside its band | `TankRegulator`, automatically |
| Stop the pump on a bad read | `TankRegulator`, automatically |
| Read the tank and pace the session to it | **The agents** |
| Request a deeper charge before a demanding phase | **The agents** |
| Set the duty cycle, open SOL3 | Nobody but the regulator |

If you want the agents actually turning the pump on and off, say so and
this section changes — but then the regulator has to stop doing it too,
because two things driving one pump is worse than either.

---

## One sign convention, stated everywhere

**The doc and the code currently disagree, and this is the error that
makes an emergency stop seal you in instead of venting.**

- `actual-vacuum-cup-design.md` § Anti-Detachment reads in **absolute**
  pressure: rising toward atmosphere = losing vacuum = working loose.
- The harness code reads in **vacuum below atmosphere**: a good seal holds
  a *high* number, and falling means losing grip.

Both are internally consistent. Together they are a trap.

**Decision for this plan: vacuum below atmosphere, everywhere.** 0 = open
to air, 50 = a working shell seal, 78.8 = the sensor rail. Every number in
this document and every number on the UI is in those units. The cup doc's
anti-detachment paragraph should be rewritten to match, as a separate
change.

---

## What already exists

| Piece | File | State |
|---|---|---|
| Tank regulator, hysteresis, clamp | `safety/tank.go` | Built, unwired |
| Zone regulator, feed/vent interlock | `safety/zone.go` | Built, unwired |
| Pulse generator, 5–13 Hz | `safety/pulse.go` | Built, unwired |
| Insert-only action vocabulary | `harness/zoneaction.go` | Built, in use |
| Four mode presets | `harness/modes.go` | Built, unwired |
| Anti-detachment monitor | `cmd/chat/detachment.go` | Built **and wired** |
| Guardian veto | `cmd/chat/guardian.go` | Built **and wired** |
| Chat UI and sidebar | `cmd/chat/ui.go` | Built, no patterns |

The four presets in `harness/modes.go`, in mmHg on the insert:

```
Hold          35 → 35
Engorge       55 → 55
Pulse         30 ↔ 45  at 8 Hz
Alternating   20 ↔ 50  dwell 2.5 s      (not a frequency — see below)
```

**Alternating is unresolved and is yours to settle.** It was built as a
slow level swap on the insert because `PulseGenerator` clamps to 5–13 Hz,
so 0.4 Hz would be clamped up and silently become a Pulse. The cup doc's
"alternating" probably meant alternating *zones* — shell then insert —
which the ownership table above forbids. Either the mode means levels, or
the ownership rule has an exception. It cannot mean zones and also leave
the shell alone.

**Every intensity number above is NOT BENCH CALIBRATED.** So is the
duty→mmHg curve they rest on, `chargeDuty = 0.7`, the tank band, and both
deadbands.

---

## What this plan builds

### Phase A — the pattern catalog

A pattern is a named list of steps on the **insert**. One file,
`harness/pattern.go`, with no `Zone` type of its own — it reuses
`harness.Zone` from `zoneaction.go`, which is what the deleted draft got
wrong.

A step is: hold, ramp, pulse, or rest. Each carries mmHg and seconds, and
a pulse carries Hz. Patterns are data; the catalog is a map.

Validation at construction, not at run time: a pattern whose any step
exceeds `limits.MaxPressureStimulationMmHg`, or whose pulse Hz is outside
5–13, does not exist. Refuse to build it, with the reason.

### Phase B — the runner

Walks the steps against `safety.ZoneRegulator` and `safety.PulseGenerator`
for the insert. Takes time as an argument the way `TickAt(now)` does, so
it is testable without sleeping.

It does not touch the shell. It cannot: it is given an insert regulator,
not a machine.

Stop vents and latches. Pause holds at the current step's level — **not at
zero**, because dropping the insert to zero and back is itself a
sensation, and a pause should not be one.

### Phase C — the UI

Pattern buttons in the sidebar, and a two-zone readout.

Two things the current page does not have:

1. **You can see both chambers, and the tank.** Today the page shows one
   intensity. Patterns on the insert while the monitor works the shell is
   two things moving, and one number cannot show that. The tank is the
   third: when it sags, a pattern stops being able to hit its numbers, and
   without the readout that looks like the pattern misbehaving.
2. **The shell is visibly not a control.** It gets a readout and a vent
   button, and no slider. The asymmetry is the design, so the page should
   look asymmetric.

Sketch, as it would sit in the sidebar:

```
┌─ CUP ─────────────────────────────┐
│                                   │
│  INSERT            42 mmHg        │
│  ████████████░░░░░░░░   cap 70    │
│                                   │
│  SHELL             48 mmHg        │
│  ██████████████░░░░░░   holding   │
│  anti-detachment: watching        │
│                       [ VENT ]    │
│                                   │
│  TANK              62 mmHg        │
│  ██████████████████░░   charging  │
└───────────────────────────────────┘

┌─ PATTERNS ────────────────────────┐
│  Hold              35, steady     │
│  Engorge           55, steady     │
│  Pulse          ▶  30–45 at 8 Hz  │
│  Alternating       20–50 / 2.5 s  │
└───────────────────────────────────┘
```

Big type, high contrast, numbers not prose. The running pattern is marked.
Each zone keeps one colour on every page.

### Phase D — the agents' understanding

The five teaching points above, written into the Planner, Operator and
Monitor prompts, with a drift guard test of the kind
`safety/limits/zonedrift_test.go` already uses — a hand-written number in
a prompt went stale once tonight and cost four playthroughs.

Teaching is not the same as trusting. Each point needs the code-side
refusal that makes it true whether the model cooperates or not:

| Taught | Enforced by |
|---|---|
| Only the insert is yours | `ZoneFor` has no shell constant — already true |
| 5–13 Hz only | `PulseGenerator` clamps — already true |
| Pace to the tank | Nothing yet. The regulator keeps the tank legal, but no code stops a plan that asks for more than the tank can give; it just quietly undershoots. **This is the gap.** |
| Never narrate removal under vacuum | Nothing. Prompt-only, and it stays prompt-only unless you want a refusal. |

Two new things the agents need before they can pace anything:

1. **The tank reading has to reach them.** Today it does not — nothing in
   the session loop reads ch1. The Monitor needs it in its view and the
   Planner needs it when it sets a phase.
2. **"Charge deeper first" has to be a thing they can ask for**, and a
   thing that can be refused with a reason, the way `ZoneFor` refuses.
   An ask that silently does nothing is worse than no ask.

---

## Non-goals

- Driving the shell from a pattern or from an agent.
- Any pattern that closes or obstructs the open channel.
- Alternating between zones (until the question above is settled).
- Calibrating the duty→mmHg curve. That is bench work, not UI work.
- Replacing the chat. Patterns sit beside the agents, not instead of them.

## Anti-goals — things that would make this a failure even if it ran

- A pattern that can detach the cup.
- A UI where the shell looks like a volume knob.
- A pattern that keeps running after a safeword.
- An agent that narrates removing the cup under vacuum.
- Two intensity numbers on screen with no label saying which chamber.

---

## Open questions

1. **Pattern vs Operator precedence.** A pattern is running on the insert
   and the Operator sets an intensity. Who wins? *Not yet answered.*
2. **Alternating: levels or zones?** See above.
3. **Does "handle the two-part cup" mean the Operator may set the shell?**
   This plan assumes not.
4. **Should a plan the tank cannot sustain be refused, or just undershoot
   visibly?** Refusing is honest and may feel like the machine arguing.
   Undershooting is quiet and may read as the pattern being broken. This
   plan does not choose.
5. **Do the agents drive the pump at all?** This plan says no — see
   "Topping the tank off" above.

## Still true, and not this plan's job

- Solenoid polarity is unverified. If inverted, the emergency stop seals
  instead of venting. Flagged CRITICAL in both cup docs.
- Ports are not modelled on either chamber. Neither zone has a vacuum or
  vent connection yet.
- Passive relief is specced at 85–100 mmHg, above the ~78.8 mmHg sensor
  rail — the sensor cannot see the valve crack.
- The arm64 binary has never been executed.
