# UI — Design

**Date:** 2026-12-17
**Status:** approaches chosen by Morris in conversation.

---

## 1. Intent

Give the Go harness a face, by porting the existing Qt UI rather than
designing a new one.

**Why now:** the Go harness is replacing the C++ app and currently has a
read-only dashboard with five endpoints behind it. The Qt GUI is 18,945
lines of already-made design decisions.

## 2. What already exists (and must not be redesigned)

Found in `/home/morris/apps/src/gui/`:

| File | Lines | What it settles |
|---|---|---|
| `MainWindow.cpp` | 1,149 | 7-card dashboard, 5-button nav, status bar |
| `SettingsPanel.cpp` | 1,097 | 7 settings tabs and their groups |
| `styles/ModernMedicalStyle.cpp` | 585 | the palette |
| `CustomPatternEditor.cpp` | 2,313 | pattern editing |
| `CalibrationInterface.cpp` | 1,070 | calibration flow |

**Dashboard cards:** Vacuum Cycle Selection · Real-Time Pressure
Monitoring · Arousal Level Monitoring · System Control · System Status ·
Execution Mode · Clitoral Pulser

**Nav:** Main Control · Safety Panel · Settings · Diagnostics ·
Emergency Stop

**Settings tabs:** Safety · Calibration · Arousal Thresholds · Milking
Mode · Hardware · Display · Diagnostics

**Palette** (every value commented "Darker for better contrast"):
`#1565C0` blue · `#1B5E20` green · `#E65100` orange · `#B71C1C` red ·
`#4A148C` purple · `#FAFAFA` background · `#212121` text ·
`#616161` secondary

## 3. The constraint that forced a decision

`MainWindow.cpp:59` — `setMinimumSize(1200, 800)`, then
`showMaximized()`. The Qt UI was built for a desktop monitor.

The touchscreen on the front of the controller is far smaller. Rendered
at 800x480, card titles land near 7px and nav buttons near 9mm — under
the ~11mm a fingertip reliably hits.

## 4. Decisions

1. **Two faces, one server.** (Morris) Full dashboard for a laptop or
   tablet; a separate cut-down screen for the controller.

2. **Full dashboard is a port, not a redesign.** Same 7 cards, same 5
   nav buttons, same status bar, same palette.

3. **Settings is a port.** Same 7 tabs and groups.

4. **Controller face — two readouts, three buttons.** (Morris)
   - Pressure and Arousal at ~84px
   - PAUSE / HOLD / END, ~118px tall (~22mm on a 7" panel)
   - The existing status bar, including "ANTI-DETACHMENT ACTIVE"

5. **No touchscreen control may present itself as an emergency stop.**
   The red END button ends a session. The physical e-stop button on
   GPIO 21, and the separate e-stop binary, remain the only emergency
   stop. The Qt nav bar's "EMERGENCY STOP" button does not port to the
   controller face.

6. **Palette ported verbatim.** Those contrast values were tuned
   deliberately and Morris has low vision.

## 4a. The scale factor — port this, and fix it

`ModernMedicalStyle` has a global UI scale, clamped 0.5x to 4x
(`ModernMedicalStyle.cpp:106`), applied through `scaleValue()` to every
font size **and** every spacing unit:

    getDisplayTitle() -> scaleValue(32)   getBody()    -> scaleValue(14)
    getHeadline()     -> scaleValue(20)   getCaption() -> scaleValue(12)
    Spacing::getBaseUnit() -> scaleValue(8)

This is the right mechanism and it is the single most important thing in
the port: it is how the UI serves low vision, and it is also what would
make the ported dashboard usable on a smaller panel.

**Three things are broken, all verified:**

1. **`setScaleFactor()` is never called.** Nothing in the codebase
   invokes it. The scale is permanently 1.0.
2. **The Font Settings controls do nothing.** `m_fontSizeNormalSpin`
   (range 8-32) and `m_fontSizeLargeSpin` (range 12-48) are created,
   ranged and defaulted, then never read — no signal, no query. They are
   not connected to the scale factor or to anything else.
3. **The theme selector does nothing.** `m_themeCombo` offers Light,
   Dark and High Contrast and is never read.

So the accessibility features in the Qt app are decorative. Morris has
low vision; this is the defect that matters most.

**Port decision:** the scale factor is the design, the spinboxes are
not. In CSS it maps directly onto a `--ui-scale` custom property on
`:root` with every size expressed against it, which is both the faithful
port and the simpler implementation.

- Settings > Display gets **one** scale control, 0.5x to 4x, that
  actually takes effect.
- The two dead spinboxes do not port.
- **High Contrast must actually work**, or not be offered.

Per the config design, the scale is a display setting and applies live.

## 5. Non-goals

- Redesigning the visual language.
- Touching the e-stop binary.
- Porting `CustomPatternEditor` in this work.

## 6. Anti-goals

**What would make this a failure even if it worked:**

- A touchscreen button that looks like a safety control.
- Text small enough to fail someone with low vision — the reason the
  controller face exists at all.
- A second visual language competing with ModernMedicalStyle.

## 7. Constraints

- Go 1.21, no cgo, cross-builds for Pi 4 (arm64).
- Browser kiosk delivery (Chromium on the Pi) — chosen earlier.
- The API today is read-only: 5 GET endpoints, none reaching
  GameDirector. Control endpoints do not exist yet and are a
  prerequisite for every button named here.

## 8. Left to the builder

- CSS approach and how the two faces share it.
- How the controller face is addressed (separate route assumed).
- Which card renders which agent's data.

## 9. Open

- **What screen is physically mounted on the controller.** Morris has
  not said, and chose the two-face approach partly because it survives
  any answer. The 800x480 figure is Claude's assumption from the 7"
  official panel and is unconfirmed.
- Mistral LLM placement (likely `DialogueAgent`), out of scope here.
