# Config Layer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the harness a YAML config file that a settings page can read and write, with `safety/limits` as an enforced floor, and remove the mbar/mmHg split.

**Architecture:** A new `config` package owns the file. `config/harness.yaml` is organised by the Qt SettingsPanel's tabs and groups, not by the Go structs. Loading clamps every safety ceiling to `safety/limits` and records each clamp; the clamp record is surfaced through `/api/v1/status`. `SafetyGuardianConfig`'s mbar fields become mmHg.

**Tech Stack:** Go 1.21, `gopkg.in/yaml.v3` (already in the module cache), no cgo, cross-builds arm64.

**Spec:** `docs/superpowers/specs/2026-12-17-config-layer-design.md`

## Global Constraints

- Go 1.21, `CGO_ENABLED=0`, must cross-build `GOOS=linux GOARCH=arm64`.
- `safety/limits` values are copied from the C++ and **must not be edited** to accommodate a config.
- The e-stop binary and its constants are not touched.
- mmHg everywhere internally. 1 mmHg = 1.33322 mbar.
- Safety ceilings and targets apply live; intervals, buffer sizes and sampling rates are restart-only and must be labelled as such in the config file.
- A config above the floor is **clamped and logged at ERROR**, never a refusal to boot.
- During a running session, a ceiling may move **down only**.
- No secrets, addresses, VINs or LAN IPs in the config file or its defaults.

## Facts pinned from the code (do not re-derive)

| Value | Where | Number |
|---|---|---|
| `MaxPressureStimulationMmHg` | `safety/limits` | 75.0 |
| `WarningThresholdMmHg` | `safety/limits` | 60.0 |
| `EmergencyStopPressureMmHg` | `safety/limits` | 80.0 |
| `TissueDamageRiskMmHg` | `safety/limits` | 150.0 |
| `DefaultDetachmentThresholdMmHg` | `safety/limits` | 50.0 |
| `MaxPressureMbar` default | `safety/safetyguardian.go:117` | 200.0 (= 150.0 mmHg) |
| `MinPressureMbar` default | `safety/safetyguardian.go:118` | -100.0 (= -75.0 mmHg) |
| `MaxVacuumMbar` default | `safety/safetyguardian.go:119` | 150.0 (= 112.5 mmHg) |
| `MaxTemperatureC` default | `safety/safetyguardian.go:123` | 80.0 |
| Enforced at | `safety/safetyguardian.go` | 430, 448, 462, 548 |
| C++ `DEFAULT_MAX_PRESSURE` | `apps/src/safety/SafetyManager.h:179` | 75.0 mmHg |
| C++ `DEFAULT_WARNING_THRESHOLD` | `apps/src/safety/SafetyManager.h:180` | 60.0 mmHg |
| Qt max-pressure spin range | `apps/src/gui/SettingsPanel.cpp:103` | 50.0–100.0 mmHg |
| Qt warning-threshold range | `apps/src/gui/SettingsPanel.cpp:109` | 30.0–100.0 mmHg |
| Qt anti-detachment range | `apps/src/gui/SettingsPanel.cpp:115` | 20.0–80.0 mmHg |

**Every SafetyGuardian sensor feed is nil.** The setter that installs all
five (`safety/safetyguardian.go:296-305`: pressure, vacuum, temperature,
intensity, motion violations) has **no caller anywhere in the repo**, and
there is no temperature sensor in `hardware/` or in the C++ at all. So the
checks at 430, 448, 462 and 548 return early every time and the whole
SafetyGuardian checking layer never runs. This slice sets the ceilings those
checks will use; it does **not** wire the sensors, and must not be read as
making the layer live. Wiring it is its own slice, and the clamp tests here
are what make that slice safe to do.

**The Go default is the outlier.** The C++ defaults (75 / 60 mmHg) match `safety/limits` exactly. `SafetyGuardianConfig`'s 200 mbar is a placeholder that converts to 150 mmHg — nearly twice the e-stop trip.

**The Qt panel's own range is also wrong by this plan's standard:** it permits 100 mmHg, above the 80 mmHg e-stop trip. Task 2 fixes the ceiling in Go; the UI port must narrow the spin range to match, and that is recorded in Review Focus.

## Deliberately out of this slice

- **Profiles (spec decision 6).** The spec keeps profiles as "a UI layer on
  top of B"; they are presets over these same fields and add no mechanism.
  They belong to the settings-page slice, and the default profile contents
  with them.
- **The non-safety tabs' individual fields.** Task 1 pins the `Safety` tab's
  `PressureLimits` group exactly, because Tasks 2-4 consume it. The other six
  tabs get their group structs from the Qt panel's own groups (spec section
  8a), and their field names and defaults are the builder's to read off
  `SettingsPanel.cpp`; nothing in this slice reads them, so this plan does not
  enumerate ~170 fields it would only be transcribing.
- **`MaxTemperatureC`.** Settled by Morris: it is the machine's own internal
  temperature, so the machine does not overheat — electronics, not body
  contact. It therefore needs no tissue floor and does not belong in the
  Safety tab. Task 1 places it in the **Hardware** tab; nothing clamps it.
  It is also inert today (see below), so this slice gives it a home and a
  default and no enforcement.

## Review Focus

1. **A config whose max pressure sits between 75 and 80 mmHg** — legal against the e-stop trip but leaving the software layer no margin to fire first. Task 2's ceiling is `MaxPressureStimulationMmHg` (75), not the trip, so this is clamped; the test must prove it.
2. **A hand-edited YAML with a safety key missing entirely** — must take the floor-compliant default, not Go's zero value. A zero `MaxPressureMmHg` would make every reading an overpressure.
3. **A YAML that parses but is semantically inverted** (min above max, warning above critical) — must be reported, not silently ordered.
4. **Save-then-load round trip must preserve the clamp**, not re-clamp a value the user never set, and must not write the clamped value back as if the user chose it.
5. **A ceiling raised through the API while a session is running** — refused per decision 2, including when the raise arrives as part of a whole-file save where other fields are legal.

---

### Task 1: The config package and its file

**Files:**
- Create: `config/config.go`
- Create: `config/defaults.go`
- Test: `config/config_test.go`
- Create: `config/harness.yaml` (the shipped default)

**Interfaces:**
- Consumes: `safety/limits` constants.
- Produces:
  - `type Config struct { Safety SafetyTab; Calibration CalibrationTab; Arousal ArousalTab; Milking MilkingTab; Hardware HardwareTab; Display DisplayTab; Diagnostics DiagnosticsTab }`
  - `type PressureLimits struct { MaxPressureMmHg, WarningThresholdMmHg, AntiDetachmentThresholdMmHg, MinPressureMmHg float64 }`
  - `func Default() Config`
  - `func Load(path string) (Config, []Clamp, error)`
  - `func (c Config) Save(path string) error`
  - `type Clamp struct { Field string \`json:"field"\`; Requested float64 \`json:"requested"\`; Applied float64 \`json:"applied"\`; Limit string \`json:"limit"\` }` — the json tags are lowercase because Task 4's status test reads them that way.

- [ ] **Step 1: Write the failing test for defaults matching the floor**

```go
func TestDefaultsMatchTheSafetyFloor(t *testing.T) {
	d := Default()
	if got := d.Safety.PressureLimits.MaxPressureMmHg; got != limits.MaxPressureStimulationMmHg {
		t.Errorf("max pressure default = %v, want %v (the C++ default and the floor agree on this)", got, limits.MaxPressureStimulationMmHg)
	}
	if got := d.Safety.PressureLimits.WarningThresholdMmHg; got != limits.WarningThresholdMmHg {
		t.Errorf("warning threshold default = %v, want %v", got, limits.WarningThresholdMmHg)
	}
	if got := d.Safety.PressureLimits.AntiDetachmentThresholdMmHg; got != limits.DefaultDetachmentThresholdMmHg {
		t.Errorf("anti-detachment default = %v, want %v", got, limits.DefaultDetachmentThresholdMmHg)
	}
}
```

- [ ] **Step 2: Run it and watch it fail**

Run: `go test ./config/ -run TestDefaultsMatchTheSafetyFloor -v`
Expected: FAIL — package `config` does not exist.

- [ ] **Step 3: Define the tab structs in `config/config.go` and `Default()` in `config/defaults.go`**

The struct field order and the yaml tags follow the Qt tabs and groups in the spec's section 8a, not the Go agent structs. Every restart-only field carries a `# restart required` comment in `harness.yaml`. Each tab struct holds its groups as named sub-structs so the settings page maps one group to one struct.

- [ ] **Step 4: Run it and watch it pass**

Run: `go test ./config/ -run TestDefaultsMatchTheSafetyFloor -v`
Expected: PASS

- [ ] **Step 5: Write the failing round-trip test**

```go
func TestSaveThenLoadPreservesEveryField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.yaml")
	want := Default()
	want.Display.FontSettings.NormalPointSize = 18
	want.Safety.PressureLimits.MaxPressureMmHg = 70
	if err := want.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, clamps, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(clamps) != 0 {
		t.Errorf("a legal config was clamped: %+v", clamps)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip lost data:\n got %+v\nwant %+v", got, want)
	}
}
```

- [ ] **Step 6: Run it, watch it fail, implement `Load` and `Save`, watch it pass**

Run: `go test ./config/ -v`
Expected: FAIL then PASS. `Save` writes with `yaml.Marshal`; `Load` starts from `Default()` and unmarshals over it, so a key absent from the file keeps its floor-compliant default rather than Go's zero value (Review Focus 2).

- [ ] **Step 7: Write the failing test for an absent file**

```go
func TestLoadingAnAbsentFileGivesDefaults(t *testing.T) {
	got, clamps, err := Load(filepath.Join(t.TempDir(), "nope.yaml"))
	if err != nil {
		t.Fatalf("an absent config must mean defaults, not an error: %v", err)
	}
	if len(clamps) != 0 {
		t.Errorf("defaults must not clamp themselves: %+v", clamps)
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Error("an absent file did not produce the defaults")
	}
}
```

- [ ] **Step 8: Run it, watch it fail, make it pass**

Run: `go test ./config/ -v`
Expected: FAIL then PASS.

- [ ] **Step 8a: Write the failing test for Review Focus 2 — a safety key absent from the file**

```go
// A hand-edited file that omits a safety key must take the floor-compliant
// default, never Go's zero value: a zero ceiling makes every reading an
// overpressure.
func TestAnOmittedSafetyKeyTakesTheDefaultNotZero(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.yaml")
	// A file with the group present but max_pressure_mmhg missing.
	if err := os.WriteFile(path, []byte("safety:\n  pressure_limits:\n    warning_threshold_mmhg: 55.0\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	got, _, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Safety.PressureLimits.MaxPressureMmHg != limits.MaxPressureStimulationMmHg {
		t.Errorf("omitted max pressure = %v, want the default %v",
			got.Safety.PressureLimits.MaxPressureMmHg, limits.MaxPressureStimulationMmHg)
	}
	if got.Safety.PressureLimits.WarningThresholdMmHg != 55.0 {
		t.Error("the key that WAS present was not honoured")
	}
}
```

- [ ] **Step 8b: Run it, watch it fail or pass, and make it pass**

Run: `go test ./config/ -run TestAnOmittedSafetyKey -v`
Expected: FAIL then PASS. If it passes first time, `Load` already unmarshals over `Default()`; say so in the ledger rather than removing the test.

- [ ] **Step 9: Write `config/harness.yaml` from `Default()` and assert the shipped file loads clean**

```go
func TestTheShippedConfigLoadsWithoutClamping(t *testing.T) {
	got, clamps, err := Load("harness.yaml")
	if err != nil {
		t.Fatalf("the shipped config does not load: %v", err)
	}
	if len(clamps) != 0 {
		t.Errorf("the shipped config violates the floor: %+v", clamps)
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Error("harness.yaml has drifted from Default(); regenerate it")
	}
}
```

- [ ] **Step 10: Run the package suite and commit**

Run: `go test ./config/ -race -count=1`
Expected: ok

```bash
git add config/
git commit -m "feat(config): tab-shaped config file with floor-compliant defaults"
```

---

### Task 2: The floor, the clamp, and the clamp record

**Files:**
- Create: `config/clamp.go`
- Test: `config/clamp_test.go`
- Modify: `config/config.go` (Load calls the clamp)

**Interfaces:**
- Consumes: Task 1's `Config`, `Clamp`, `Load`.
- Produces:
  - `func (c *Config) ClampToFloor() []Clamp`
  - `func (c Config) Validate() []error`

- [ ] **Step 1: Write the failing test — the Go default is above the floor**

```go
func TestTheOldGoDefaultIsClampedToTheFloor(t *testing.T) {
	c := Default()
	// 200 mbar, the pre-config SafetyGuardian default, is 150.0 mmHg.
	c.Safety.PressureLimits.MaxPressureMmHg = 150.0
	clamps := c.ClampToFloor()

	if got := c.Safety.PressureLimits.MaxPressureMmHg; got != limits.MaxPressureStimulationMmHg {
		t.Errorf("max pressure = %v, want %v", got, limits.MaxPressureStimulationMmHg)
	}
	if len(clamps) != 1 {
		t.Fatalf("got %d clamps, want 1: %+v", len(clamps), clamps)
	}
	if clamps[0].Requested != 150.0 || clamps[0].Applied != limits.MaxPressureStimulationMmHg {
		t.Errorf("the clamp record does not describe what happened: %+v", clamps[0])
	}
}
```

- [ ] **Step 2: Write the failing test for Review Focus 1 — the no-margin band**

```go
// A ceiling between the stimulation max (75) and the e-stop trip (80) is
// legal against the trip but leaves the software layer no room to act
// first, which defeats the point of having one.
func TestACeilingBelowTheTripButAboveTheMaxIsStillClamped(t *testing.T) {
	c := Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 79.0
	clamps := c.ClampToFloor()
	if got := c.Safety.PressureLimits.MaxPressureMmHg; got != limits.MaxPressureStimulationMmHg {
		t.Errorf("max pressure = %v, want %v: the e-stop must never be the first thing to fire", got, limits.MaxPressureStimulationMmHg)
	}
	if len(clamps) != 1 {
		t.Errorf("got %d clamps, want 1", len(clamps))
	}
}
```

- [ ] **Step 3: Run both, watch them fail**

Run: `go test ./config/ -run Clamp -v`
Expected: FAIL — `ClampToFloor` undefined.

- [ ] **Step 4: Implement `ClampToFloor` in `config/clamp.go`**

Ceilings and their floors: `MaxPressureMmHg` → `limits.MaxPressureStimulationMmHg`; `WarningThresholdMmHg` → `limits.WarningThresholdMmHg`; `AntiDetachmentThresholdMmHg` → `limits.DefaultDetachmentThresholdMmHg`. Each clamp appends a `Clamp` naming the field, the requested value, the applied value, and the `limits` constant that bound it. Lowering is never clamped.

- [ ] **Step 5: Run them and watch them pass**

Run: `go test ./config/ -run Clamp -v`
Expected: PASS

- [ ] **Step 6: Write the failing test for Review Focus 3 — inverted values**

```go
func TestInvertedLimitsAreReportedNotReordered(t *testing.T) {
	c := Default()
	c.Safety.PressureLimits.MinPressureMmHg = 90
	c.Safety.PressureLimits.MaxPressureMmHg = 70
	errs := c.Validate()
	if len(errs) == 0 {
		t.Fatal("a min above the max was accepted")
	}
	if c.Safety.PressureLimits.MinPressureMmHg != 90 {
		t.Error("Validate reordered the values; it must report, not repair")
	}
}
```

- [ ] **Step 7: Run it, watch it fail, implement `Validate`, watch it pass**

Run: `go test ./config/ -v`
Expected: FAIL then PASS. `Validate` reports and never mutates.

- [ ] **Step 8: Write the failing test for Review Focus 4 — a clamp is not written back as the user's choice**

```go
func TestAClampedValueIsNotSavedAsIfChosen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.yaml")
	c := Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 150.0
	if err := c.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	_, clamps, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(clamps) != 1 {
		t.Fatalf("the clamp disappeared on reload: %+v", clamps)
	}
	// Loading must not rewrite the file; the out-of-range request stays on
	// disk so the settings page can show what was asked for and refused.
	again, clamps2, err := Load(path)
	if err != nil || len(clamps2) != 1 {
		t.Errorf("a second load disagreed with the first: %+v %v", clamps2, err)
	}
	if again.Safety.PressureLimits.MaxPressureMmHg != limits.MaxPressureStimulationMmHg {
		t.Error("the clamp was not applied on the second load")
	}
}
```

- [ ] **Step 9: Run it, watch it fail or pass, make `Load` clamp without rewriting, run the suite, commit**

Run: `go test ./config/ -race -count=1`
Expected: ok

```bash
git add config/
git commit -m "feat(config): clamp safety ceilings to the floor and record every clamp"
```

---

### Task 3: SafetyGuardian speaks mmHg

**Files:**
- Modify: `safety/safetyguardian.go` (struct at 89-96, defaults at 115-123, enforcement at 430, 448, 462, 548)
- Test: `safety/safetyguardian_config_test.go`

**Interfaces:**
- Consumes: Task 1's `config.Config`.
- Produces: `func (a *SafetyGuardianAgent) ApplyConfig(c config.Config) error` and a `SafetyGuardianConfig` whose pressure fields are `MaxPressureMmHg`, `MinPressureMmHg`, `MaxVacuumMmHg`.

- [ ] **Step 1: Write the failing test that the mbar spelling is gone**

```go
func TestNoMbarFieldSurvives(t *testing.T) {
	ty := reflect.TypeOf(SafetyGuardianConfig{})
	for i := 0; i < ty.NumField(); i++ {
		if strings.Contains(strings.ToLower(ty.Field(i).Name), "mbar") {
			t.Errorf("field %s still uses mbar; two pressure units is the bug this slice exists to remove", ty.Field(i).Name)
		}
	}
}
```

- [ ] **Step 2: Write the failing test that the agent takes its limits from config**

```go
func TestApplyConfigSetsTheEnforcedCeiling(t *testing.T) {
	a := NewSafetyGuardianAgent()
	c := config.Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 70
	if err := a.ApplyConfig(c); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	if got := a.config.MaxPressureMmHg; got != 70 {
		t.Errorf("enforced ceiling = %v, want 70", got)
	}
}
```

- [ ] **Step 3: Run both and watch them fail**

Run: `go test ./safety/ -run "Mbar|ApplyConfig" -v`
Expected: FAIL

- [ ] **Step 4: Rename the three fields to mmHg, convert the defaults, and update the four enforcement sites**

Defaults become `MaxPressureMmHg: limits.MaxPressureStimulationMmHg` (75.0), `MinPressureMmHg: -75.0` (the converted -100 mbar), `MaxVacuumMmHg: limits.MaxPressureStimulationMmHg` (75.0, down from the 112.5 the old 150 mbar converted to). The message strings at 430, 448 and 462 change their unit from `mbar` to `mmHg`. `MaxTemperatureC` is out of scope and unchanged.

Touch only these fields and their use sites. **Do not run `gofmt -w safety/`** — format only the lines you edited, or an unrelated reformat will bury the change.

- [ ] **Step 5: Run them and watch them pass**

Run: `go test ./safety/ -run "Mbar|ApplyConfig" -v`
Expected: PASS

- [ ] **Step 6: Write the failing test for Review Focus 5 — a ceiling may not rise mid-session**

```go
func TestACeilingCannotRiseWhileASessionRuns(t *testing.T) {
	a := NewSafetyGuardianAgent()
	c := config.Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 60
	if err := a.ApplyConfig(c); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	a.SetSessionActive(true)

	raised := c
	raised.Safety.PressureLimits.MaxPressureMmHg = 75
	if err := a.ApplyConfig(raised); err == nil {
		t.Error("a raised ceiling was accepted mid-session")
	}
	if got := a.config.MaxPressureMmHg; got != 60 {
		t.Errorf("ceiling moved to %v despite the refusal", got)
	}

	lowered := c
	lowered.Safety.PressureLimits.MaxPressureMmHg = 50
	if err := a.ApplyConfig(lowered); err != nil {
		t.Errorf("lowering a ceiling mid-session must always be allowed: %v", err)
	}
}
```

- [ ] **Step 7: Run it, watch it fail, add `SetSessionActive` and the down-only rule, watch it pass**

Run: `go test ./safety/ -race -count=1`
Expected: ok. The refusal returns an error naming the field and both values; a whole-file save containing one illegal raise is refused as a whole, so the caller cannot half-apply it.

- [ ] **Step 8: Run the full suite and commit**

Run: `go test ./... -race -count=1`
Expected: all packages ok

```bash
git add safety/
git commit -m "fix(safety): one pressure unit, and ceilings that come from config"
```

---

### Task 4: Boot wiring and the clamp report

**Files:**
- Modify: `cmd/server/main.go`
- Modify: `api/handlers.go` (handleStatus)
- Modify: `api/server.go` (carry the config and clamps)
- Test: `api/status_config_test.go`

**Interfaces:**
- Consumes: Task 1's `Load`, Task 2's `Clamp`, Task 3's `ApplyConfig`.
- Produces: `func (s *Server) SetConfig(c config.Config, clamps []config.Clamp)`; `GET /api/v1/status` gains a `config` object with `clamped` and `path`.

- [ ] **Step 1: Write the failing test that status reports a clamp**

```go
func TestStatusReportsEveryClamp(t *testing.T) {
	s := NewServer(0)
	c := config.Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 150.0
	clamps := c.ClampToFloor()
	s.SetConfig(c, clamps)

	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/status", nil))

	var body struct {
		Config struct {
			Clamped []struct {
				Field     string  `json:"field"`
				Requested float64 `json:"requested"`
				Applied   float64 `json:"applied"`
			} `json:"clamped"`
		} `json:"config"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("status is not the shape the settings page reads: %v", err)
	}
	if len(body.Config.Clamped) != 1 {
		t.Fatalf("got %d clamps in status, want 1 — a silent clamp is the anti-goal", len(body.Config.Clamped))
	}
	if body.Config.Clamped[0].Requested != 150.0 {
		t.Errorf("status does not say what was asked for: %+v", body.Config.Clamped[0])
	}
}
```

- [ ] **Step 2: Run it and watch it fail**

Run: `go test ./api/ -run TestStatusReportsEveryClamp -v`
Expected: FAIL — `SetConfig` undefined.

- [ ] **Step 3: Add `SetConfig` and the `config` object in `handleStatus`**

`SetConfig` stores under `s.mu` like every other field; `handleStatus` reads it through an accessor, following the `started()` and `orchestratorRef()` pattern added in the control-endpoints slice. An empty clamp list serialises as `[]`, not `null`, so the page can render it without a nil check.

- [ ] **Step 4: Run it and watch it pass**

Run: `go test ./api/ -run TestStatusReportsEveryClamp -v`
Expected: PASS

- [ ] **Step 5: Add a `-config` flag and wire boot in `cmd/server/main.go`**

Default `config/harness.yaml`. On boot: `Load`, then log every clamp at ERROR naming field, requested, applied and the bounding constant, then `Validate` and log each error, then `ApplyConfig` on the SafetyGuardian, then `SetConfig` on the API server. A clamp never stops the boot; a `Validate` error never stops the boot. An unreadable-but-present file is fatal, because that is a typo the operator must see rather than a silent fall back to defaults.

- [ ] **Step 6: Verify the clamp is visible at runtime, not just in tests**

```bash
printf 'safety:\n  pressure_limits:\n    max_pressure_mmhg: 150.0\n' > /tmp/claude-1000/s/629272937397/scratchpad/bad.yaml
go build -o bin/vacuum-agents ./cmd/server/
./bin/vacuum-agents --port 8099 --config /tmp/claude-1000/s/629272937397/scratchpad/bad.yaml 2>&1 | grep -i clamp
curl -s http://127.0.0.1:8099/api/v1/status | python3 -m json.tool | grep -A6 '"config"'
```
Expected: an ERROR line naming 150 → 75, and a `clamped` array with one entry in the status body. Stop the process afterwards.

- [ ] **Step 7: Run the full suite, vet, cross-build, and commit**

Run:
```bash
go test ./... -race -count=1 && go vet ./... && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o /dev/null ./cmd/server/
```
Expected: all packages ok, vet clean, cross-build ok

```bash
git add cmd/ api/
git commit -m "feat(config): load at boot, clamp loudly, and report it in status"
```
