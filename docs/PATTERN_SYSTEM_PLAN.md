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
grip band 10–50 mmHg    hard cap 75    emergency trip 80
```

**Its one job is grip.** It is not a sensation control and it is not an
engorgement control. It holds the cup on your body, and that is all it
does in this plan.

Engorging the labia is a real thing the machine should eventually do, at
30–50 mmHg — but it is a **later pattern with its own numbers**, not
something the shell does as a side effect of holding on. The cup doc's
"Leg Zone: 30–50 mmHg steady, for engorgement" describes that future
pattern, not the shell's job today.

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

| Zone | Driven by | Bounded by |
|---|---|---|
| Shell | **The Operator** | 10–50 mmHg while the insert is engaged; below 10 clamps up |
| Insert | The Operator | The session cap |
| Tank | The tank regulator, automatically | Agents read it and pace to it; they never set duty |

**Decided 2026-12-25: the Operator drives both zones, and the Operator
owns anti-detachment.** The earlier draft of this plan refused the shell to
the agents outright. That is no longer the design.

What replaced the refusal is a bound. The Operator can tighten or ease the
grip anywhere in the working band; it cannot take the grip off you while
you are hooked onto the insert. The shell's floor and the vent interlock
are the whole of the protection, and they are code, not prompt text.

### The shell's bounds, exactly

`harness/zoneaction.go` currently has no shell constant at all — `ZoneFor`
refuses `shell`, `outer`, `outer_chamber`, `avl` and `tank` by name. **That
has to change**: the Operator now needs a word for the shell. What does not
change is that every shell setpoint passes through bounds it cannot argue
with.

| Rule | Behaviour |
|---|---|
| Floor, insert engaged | Below 10 mmHg clamps up to 10, and the Operator is told it was clamped |
| Ceiling | 50 mmHg in the grip band; the 75 mmHg hard cap still stands above it |
| Venting the shell | Locked until the insert has read zero **for a full second** |
| Before the session | Shell sits at 0. Nothing to grip: the cup is in your hand |
| At session start | Seals automatically. Be in position before you click the game |

**Clamp, not refuse** — Claude's call. A refusal makes the Operator retry or
stall mid-scene; a clamp keeps the machine moving and still records that the
agent reached for something it could not have. This is what `cap()` already
does with intensity.

**The one-second hold is a hold, not a sample.** A single noisy reading at
zero must not unlatch the shell vent. The insert has to stay at zero for a
continuous second.

### Anti-detachment: the Operator drives, the monitor backstops

The Operator watches the seal and chooses the response. The monitor stops
being a controller and becomes a backstop with exactly two triggers:

| Trigger | What the monitor does |
|---|---|
| No Operator turn for **90 seconds** | Takes the shell back and holds it safe until the Operator speaks again |
| Hard trip while the insert is engaged | Vents and **ends the session**, logged as a fault |

**Why the 90-second deadline exists.** A hung model's last setpoint stays
latched, and a dead agent's grip setting looks identical to a live one.
Without a deadline the backstop never fires, because nothing reports a
failure — the machine just keeps holding whatever it was last told. Mistral
turns in this harness have run 30–60 s on a slow turn, so 90 clears a slow
turn without letting a hung agent own the grip for minutes.

**Why a trip ends the session.** The trip means the seal was failing while
you were engaged. That is not a scene beat, and an Operator narrating
through a grip failure is worse than a session that stops and gets
restarted.

Both numbers are provisional and move on the bench.

## The agents must be taught the cup

New requirement, and the reason for this revision. The Planner, Operator
and Monitor prompts currently describe one undifferentiated intensity
dial. They must instead carry:

1. **There are two chambers, and they are not alike.** The shell holds the
   cup on; its only job is grip. The insert is the sensation. The insert
   is 10–20x smaller, which is the whole reason pulsing works on it and
   would do nothing on the shell.
2. **Anti-detachment is the Operator's job, and it keeps the cup
   attached.** A shell reading that drifts toward atmosphere means the
   seal is working loose, and the Operator answers it by taking the shell
   back up. It can work the grip anywhere in 10–50 mmHg. It cannot go
   below 10 while the insert is engaged, and it cannot vent the shell
   until the insert has read zero for a full second — not because it is
   told not to, but because those are clamped in code.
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

**A pattern is a request, not a command.** Clicking one does not reach
hardware. It goes to the **Planner**, which turns it into a plan the way it
turns anything else into a plan — so a pattern is automatically fitted to
the game's cap, and there is never a pattern and an Operator both writing
the insert. This is the decision that removes the whole precedence problem
rather than refereeing it.

Clicking a preset mid-session **replans immediately**, on the same path as
asking for anything else mid-scene.

A step is: hold, ramp, pulse, or rest. Each carries mmHg and seconds, and
a pulse carries Hz. Patterns are data; the catalog is a map.

Validation at construction, not at run time: a pattern whose any step
exceeds `limits.MaxPressureStimulationMmHg`, or whose pulse Hz is outside
5–13, does not exist. Refuse to build it, with the reason.

### Phase B — the runner

Because a pattern becomes a plan, there is no second runner driving
hardware. What this phase builds is the **translation**: pattern steps into
the plan vocabulary the Planner already emits, so the Operator executes a
pattern exactly as it executes a phase it wrote itself.

If a step cannot be expressed as a plan — a pulse the Operator has no way
to ask for — that is a gap in the action vocabulary, and it gets fixed in
`zoneaction.go`, not worked around with a parallel writer.

Stop vents and latches. Pause holds at the current step's level — **not at
zero**, because dropping the insert to zero and back is itself a
sensation, and a pause should not be one.

### Phase C — the UI

Pattern buttons in the sidebar, and a three-space readout.

Three things the current page does not have:

1. **You can see all three spaces.** Today the page shows one intensity.
   The Operator working the shell while a pattern plays on the insert is
   two things moving, and one number cannot show that. The tank is the
   third: when it sags a pattern stops being able to hit its numbers, and
   without the readout that looks like the pattern misbehaving.
2. **The shell reads as grip, not as sensation.** It is the only thing
   holding the cup on you, so its readout says whether it is holding —
   not how strong it feels. No slider: you do not set the shell, the
   Operator does, within 10–50.
3. **You can see the grip is near its floor.** At 10 mmHg the shell is at
   the bottom of its band, and the cup is close to being held by the
   insert alone — the part with the 4 mm undercut. That is allowed, and
   it should not be silent.

Sketch, as it would sit in the sidebar:

```
┌─ CUP ─────────────────────────────┐
│                                   │
│  INSERT            42 mmHg        │
│  ████████████░░░░░░░░   cap 70    │
│                                   │
│  SHELL  grip       48 mmHg        │
│  ██████████████░░░░░░   holding   │
│  floor 10          ceiling 50     │
│                       [ VENT ]    │
│                                   │
│  TANK              62 mmHg        │
│  ██████████████████░░   charging  │
└───────────────────────────────────┘

at the floor, the shell block reads instead:

│  SHELL  grip       10 mmHg        │
│  ██░░░░░░░░░░░░░░░░░░   AT FLOOR  │
│  insert is doing the holding      │

┌─ PATTERNS ────────────────────────┐
│  Hold              35, steady     │
│  Engorge           55, steady     │
│  Pulse          ▶  30–45 at 8 Hz  │
│  Alternating       20–50 / 2.5 s  │
└───────────────────────────────────┘
```

Big type, high contrast, numbers not prose. The running pattern is marked.
Each zone keeps one colour on every page.

The **VENT** button is disabled, visibly, until the insert has read zero
for a full second — the same interlock the Operator is held to. A button
that looks live and does nothing is worse than one that is plainly greyed.

### Phase D — the agents' understanding

The five teaching points above, written into the Planner, Operator and
Monitor prompts, with a drift guard test of the kind
`safety/limits/zonedrift_test.go` already uses — a hand-written number in
a prompt went stale once tonight and cost four playthroughs.

Teaching is not the same as trusting. Each point needs the code-side
refusal that makes it true whether the model cooperates or not:

| Taught | Enforced by |
|---|---|
| The shell has a floor | Nothing yet. `ZoneFor` has no shell constant at all, so this phase both ADDS the word and adds the clamp. Shipping the word without the clamp is the one ordering mistake that must not happen |
| Shell vent waits for the insert | Nothing yet. Needs a real 1-second hold, not a sample |
| A silent Operator loses the shell | Nothing yet. 90-second deadline |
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

- Driving the shell from a **pattern**. Patterns play on the insert only;
  the Operator drives the shell.
- Engorging the labia. That is a later pattern with its own numbers.
- Any pattern that closes or obstructs the open channel.
- Alternating between zones. Settled: Alternating means levels.
- Calibrating the duty→mmHg curve. That is bench work, not UI work.
- Replacing the chat. Patterns sit beside the agents, not instead of them.

## Anti-goals — things that would make this a failure even if it ran

- Anything that can detach the cup while the insert is engaged.
- Shipping a shell setpoint the Operator can reach before shipping the
  clamp that bounds it.
- A UI where the shell looks like a sensation control. It is the grip.
- A pattern that keeps running after a safeword.
- An agent that narrates removing the cup under vacuum.
- Two intensity numbers on screen with no label saying which chamber.

---

## Decisions, and when they were made

Settled with Morris on 2026-12-25. Numbers are provisional until the
machine runs on the bench; the mechanisms are not.

| # | Decision |
|---|---|
| 1 | A preset goes to the **Planner** and becomes a plan. It never reaches hardware directly, so no pattern ever races the Operator |
| 2 | The Planner fits a preset to the game's cap, like anything else it plans |
| 3 | Clicking a preset mid-session replans immediately |
| 4 | The **Operator drives both zones** and owns anti-detachment |
| 5 | Shell band 10–50 mmHg while the insert is engaged; below 10 **clamps up**, and the Operator is told |
| 6 | The shell's only job is **grip**. Lip engorgement is a later pattern, 30–50 mmHg |
| 7 | Shell venting is locked until the insert reads zero for a **continuous second** |
| 8 | Before a session the shell is at 0 — the cup is in your hand, there is nothing to grip |
| 9 | At session start the cup **seals automatically**; be in position before clicking the game |
| 10 | The monitor is a **backstop**: 90 s of Operator silence takes the shell back; a hard trip vents and **ends the session** |
| 11 | Alternating means **levels** on the insert, never zones |
| 12 | The tank is watched by the agents and refilled by the code |
| 13 | Pressure is read as **vacuum below atmosphere** everywhere |

### Still open

- Whether a plan the tank cannot sustain should be refused or should
  undershoot visibly. The agents can see the tank either way; this is only
  about whether the machine argues.

## Still true, and not this plan's job

- Solenoid polarity is unverified. If inverted, the emergency stop seals
  instead of venting. Flagged CRITICAL in both cup docs.
- Ports are not modelled on either chamber. Neither zone has a vacuum or
  vent connection yet.
- Passive relief is specced at 85–100 mmHg, above the ~78.8 mmHg sensor
  rail — the sensor cannot see the valve crack.
- The arm64 binary has never been executed.
