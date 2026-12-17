# Config Layer — Design

**Date:** 2026-12-17
**Status:** approach B chosen by Morris; remaining calls made by Claude at
Morris's direction ("i dont know just fix it").

---

## 1. Intent

Give the harness a real configuration layer so a settings page has
something to read and write, and so the agents' limits stop being
hardcoded Go defaults.

**Why now:** there are zero config files in the repo. Every one of the
~173 settings across 7 agents is a compile-time default. Nothing can be
changed without a rebuild.

## 2. The problem this must fix

Two safety systems exist and they disagree.

| | SafetyGuardian | E-stop |
|---|---|---|
| Units | mbar | mmHg |
| Enforced at | `safetyguardian.go:430,448,462,548` | `estop/pressure.go` |
| Max vacuum | 150 mbar = **112.5 mmHg** | trips at **80 mmHg** |
| Max pressure | 200 mbar = **150 mmHg** | tissue-damage figure |
| Source | placeholder-looking | copied from C++ with line refs |

`safety/limits` is imported only by the e-stop. SafetyGuardian has never
heard of it.

Currently latent, and more completely than first written. The setter at
`safety/safetyguardian.go:296-305` installs all five sensor feeds —
pressure, vacuum, temperature, intensity, motion violations — and **nothing
in the repo calls it**. Every feed is nil, so all four checks return early
and the SafetyGuardian layer never runs at all. A settings page is exactly
what would wake it up.

## 3. Goals

- One config file, loaded at boot, writable by a settings page.
- `safety/limits` becomes the single source of truth for safety ceilings.
- A limit that leaves the software layer no margin to act before the
  e-stop is refused, not saved. **Amended 2026-12-17:** this first read
  "above the e-stop trip" (80 mmHg). That was too loose. A software
  ceiling of 79 against a hardware trip of 80 means the gentler layer
  can never fire first, which is the whole point of having two. The
  enforced ceiling is `MaxPressureStimulationMmHg` (75), which is also
  the C++ shipped default.
- mmHg everywhere internally.

## 4. Non-goals

- Changing the e-stop binary or its constants.
- A settings page (separate work; this is the layer under it).
- Per-session game config (that is `GameConfig`, passed to `CreateGame`).

## 5. Anti-goals

**What would make this a failure even if it worked:**

- Silent threshold drift: a config that quietly raises a safety ceiling.
- A setting that appears to save and does nothing until restart, with no
  indication on screen.
- Two pressure units surviving anywhere in the system.

## 6. Approaches considered

**A — Config file mirrors the code.** All 173 fields, flat. Honest and
simple; hands the user a slider on every safety number and makes the unit
split permanent. Rejected.

**B — Safety floor, then tunables.** `safety/limits` is the floor;
SafetyGuardian converts to mmHg and is clamped to it. Non-safety fields
stay freely editable. **Chosen by Morris.**

**C — Profiles only.** Named presets, no individual fields. Too coarse to
be the foundation; kept as a UI layer on top of B.

## 7. Decisions (Claude's calls, at Morris's direction)

1. **Apply timing — split.** Safety ceilings and targets apply live.
   Intervals, buffer sizes and sampling rates are restart-only, and the
   settings page must label them so.
   *Why:* `safetyguardian.go:315` reads `CheckIntervalMs` once at loop
   start — same pattern as the MotionJudge bug fixed in f693ff4. Making
   all 173 fields live means auditing every agent for cached-at-startup
   reads. Not worth it for fields nobody tunes mid-session.

2. **Ceilings move down only during a session.** Raising a safety limit
   while a session runs is refused. Lowering is always allowed.
   *Why:* it is the one change that can injure someone.

3. **mmHg everywhere internally.** The mbar fields are converted once and
   the mbar spelling is removed. 1 mmHg = 1.33322 mbar.
   *Why:* the e-stop and the C++ both use mmHg. One unit or the bug
   recurs.

4. **Floor violation clamps, loudly — it does not refuse to boot.**
   A config above the floor is clamped to the floor, logged at ERROR, and
   surfaced in `/api/v1/status`.
   *Why:* refusing to boot would leave the machine with no software safety
   layer at all. A clamped-and-noisy system is safer than no system.

5. **One file: `config/harness.yaml`.** Loaded at boot. Absent file means
   defaults, written on first save.

6. **Profiles are named presets over the same fields** — not a parallel
   mechanism. A profile that violates the floor is clamped like any other.

## 8. Constraints

- `safety/limits` values are copied from `/home/morris/apps/src/safety/
  SafetyConstants.h` and must not be edited to accommodate a config.
- The e-stop runs as a separate binary and is unaffected.
- `GameDirector` has no `SetGameConfig` by design.
- Go 1.21, no cgo, must cross-build for Pi 4 (arm64).

## 8a. The settings structure already exists

**Corrected 2026-12-17 after reading `/home/morris/apps/src/gui/
SettingsPanel.cpp` (1,097 lines).** The first draft of this document
assumed the settings structure had to be invented. It did not.

Tabs: Safety | Calibration | Arousal Thresholds | Milking Mode |
Hardware | Display | Diagnostics

Groups within them include: Pressure Limits, Safety Features, Sensor
Settings, Anti-detachment Advanced Settings, Arousal Thresholds, Milking
Zone Configuration, Milking Session Configuration, Intensity Control,
PID Control (Advanced), GPIO Pin Configuration, SPI Configuration,
Hardware Testing, Display Settings, Font Settings, Theme Settings.

**`config/harness.yaml` must be organised to match these tabs and
groups**, not to mirror the Go structs. The settings page is a port of
this panel; a config file shaped differently from the page it serves
would force a translation layer for no reason.

Two consequences:

- The mbar/mmHg problem in section 2 lands in the **Safety tab, Pressure
  Limits group**. That is the screen where the clamp must be visible.
- **Font Settings and Theme Settings already exist** as a designed
  group. Morris has low vision; this is not a nice-to-have and should
  not be dropped in the port.

See `2026-12-17-ui-port-design.md`.

## 9. Left to the builder

- YAML library choice.
- File layout within `harness.yaml`, following the tab/group structure
  in section 8a.
- How the clamp is reported through `/api/v1/status`.
- Default profile contents.

## 10. Open

- **`MaxTemperatureC` — settled 2026-12-17.** Morris: it is the machine's own
  internal temperature, so the machine does not overheat. Electronics, not
  body contact. It moves to the **Hardware** tab, takes no tissue floor and
  is not clamped. Note for whoever wires it: there is no temperature sensor
  in `hardware/` or in the C++, so the 80 °C figure has nothing behind it
  yet; on a Pi 4 the SoC itself throttles around 80-85 °C, which is worth
  knowing if that is what ends up being read.
- Mistral LLM: Morris uses it today. Where it attaches (likely
  `DialogueAgent`) is not settled and is out of scope here.
