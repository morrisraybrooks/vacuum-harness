# Dual-Chamber Vacuum Cup Implementation Guide

**Purpose**: Implement independent vacuum control for the **two-part cup_020** design (outer shell + clitoral cylinder) in the vacuum-harness system.

**Goal**: 
- **Outer shell vacuum** → Anti-detachment (holds cup in place)
- **Clitoral cylinder vacuum** → Stimulation/engorgement (independent control)

---

## 🎯 Current Hardware Support

Your existing hardware **already has partial foundation** for dual-chamber control:

### In `machine/actuator_machine.go`:
```go
// These already exist for outer chamber:
func (m *ActuatorMachine) SetOuterVacuumValve(open bool) error
func (m *ActuatorMachine) SetOuterVentValve(open bool) error
```

### In `safety/antidetachment.go`:
- Anti-detachment monitor already exists
- Uses outer chamber pressure for seal detection
- Triggers emergency vent on seal failure

---

## 🔧 Hardware Requirements

### Current State
| Component | Quantity | Status |
|-----------|----------|--------|
| Vacuum Pump | 1 | Single circuit |
| Pressure Sensor | 1 (MCP3008) | Outer chamber only |
| Solenoid Valves | 0 | None |
| Vacuum Lines | 1 | Single line |

### Required for Dual Chambers

#### **Option A: Single Pump + Valves (Recommended - Cost Effective)**
```
Vacuum Pump
    ├── Solenoid Valve 1 → Outer Shell (Anti-detachment)
    └── Solenoid Valve 2 → Clitoral Cylinder (Stimulation)
```
- **Pros**: Single pump, lower cost, shared pressure source
- **Cons**: Can't independently control pressure levels

#### **Option B: Dual Pumps (Premium)**
```
Pump 1 → Outer Shell (Anti-detachment)
Pump 2 → Clitoral Cylinder (Stimulation)
```
- **Pros**: Independent pressure control, better performance
- **Cons**: More expensive, more complex

### Pressure Sensors
| Option | Type | Cost | Precision |
|--------|------|------|-----------|
| Shared | 1x MCP3008 | Low | Good |
| Separate | 2x MCP3008 | Medium | Good |
| High-end | ADS1115 (16-bit) | Higher | Better |

**Recommendation**: Start with Option A (single pump + 2 valves) + shared MCP3008

---

## 📝 Software Changes Required

### 1. Hardware Interface Extension

**File**: `hardware/actuator/actuator.go`

```go
type DualChamberActuator interface {
    // Outer shell (anti-detachment)
    SetOuterVacuumValve(open bool) error
    SetOuterVentValve(open bool) error
    GetOuterPressure() (float64, error)

    // Clitoral cylinder (stimulation) - NEW
    SetInnerVacuumValve(open bool) error
    SetInnerVentValve(open bool) error
    GetInnerPressure() (float64, error)

    // Combined safety
    SafeState() error  // Vent BOTH chambers
}
```

### 2. Machine Implementation

**File**: `machine/actuator_machine.go`

Add inner chamber methods:
```go
// Add second pressure sensor
reader2 adc.Reader

// Inner chamber control
func (m *ActuatorMachine) SetInnerVacuumValve(open bool) error {
    return m.act.SetInnerVacuumValve(open)
}

func (m *ActuatorMachine) SetInnerVentValve(open bool) error {
    return m.act.SetInnerVentValve(open)
}

func (m *ActuatorMachine) GetInnerPressure() (float64, error) {
    p, err := m.reader2.ReadPressure(adc.InnerChamberChannel)
    return p, err
}

// Updated SafeState vents BOTH chambers
func (m *ActuatorMachine) SafeState() error {
    // Vent outer chamber
    if err := m.act.SetOuterVentValve(true); err != nil {
        return err
    }
    // Vent inner chamber
    if err := m.act.SetInnerVentValve(true); err != nil {
        return err
    }
    // Close vacuum valves
    if err := m.act.SetOuterVacuumValve(false); err != nil {
        return err
    }
    if err := m.act.SetInnerVacuumValve(false); err != nil {
        return err
    }
    return nil
}
```

### 3. ADC Channel Support

**File**: `hardware/adc/reader.go`

```go
// Add new channel constant
const (
    OuterSealChannel = iota
    InnerChamberChannel  // NEW
)
```

### 4. Anti-Detachment Monitor Update

**File**: `safety/antidetachment.go`

**Critical**: If outer seal fails, **BOTH chambers must vent**:

```go
// Updated to vent both chambers on detachment
func (s *Supervisor) checkSeal() DetachmentState {
    pressure, err := s.reader.ReadPressure(adc.OuterSealChannel)
    if err != nil {
        return StateSystemError
    }

    if pressure > limits.DetachmentThresholdMmHg {
        // Vent BOTH chambers immediately
        s.m.act.SetOuterVentValve(true)
        s.m.act.SetInnerVentValve(true)  // NEW: Also vent inner
        return StateDetached
    }
    return StateAttached
}

// Updated to monitor both chambers
func (s *Supervisor) Start() error {
    // Start monitoring outer chamber
    go s.monitorOuter()
    
    // NEW: Start monitoring inner chamber
    go s.monitorInner()
    
    return nil
}

func (s *Supervisor) monitorInner() {
    for {
        pressure, err := s.innerReader.ReadPressure(adc.InnerChamberChannel)
        if err != nil {
            s.reportError(err)
            time.Sleep(s.checkInterval)
            continue
        }
        
        // Inner chamber pressure limits
        if pressure > limits.MaxInnerPressureMmHg {
            s.VentInner()
        }
        
        time.Sleep(s.checkInterval)
    }
}

func (s *Supervisor) VentInner() {
    s.mu.Lock()
    defer s.mu.Unlock()
    if err := s.m.act.SetInnerVentValve(true); err != nil {
        s.reportError(err)
    }
}
```

### 5. Safety Guardian Update

**File**: `safety/safetyguardian.go`

Add inner chamber pressure monitoring:
```go
// Add to SafetyConfig
const (
    MaxOuterPressureMmHg = 75.0  // Anti-detachment
    MaxInnerPressureMmHg = 50.0  // Stimulation (NEW)
)

// Add to SafetyGuardianAgent
func (a *SafetyGuardianAgent) checkInnerPressureLimit() (bool, float64, string) {
    if a.getInnerPressureFunc == nil {
        return false, 0, "no inner pressure sensor"
    }
    pressure := a.getInnerPressureFunc()
    if pressure > a.config.MaxInnerPressureMmHg {
        return true, pressure, fmt.Sprintf("Inner pressure %.1f exceeds maximum %.1f mmHg",
            pressure, a.config.MaxInnerPressureMmHg)
    }
    return false, pressure, ""
}

// Update checkPressureLimit to check both
func (a *SafetyGuardianAgent) performSafetyChecks() {
    // Check outer pressure
    if ok, pressure, msg := a.checkPressureLimit(); !ok {
        a.handleViolation(msg, pressure)
    }
    
    // NEW: Check inner pressure
    if ok, pressure, msg := a.checkInnerPressureLimit(); !ok {
        a.handleViolation(msg, pressure)
    }
}
```

### 6. Session Management

**File**: `harness/session.go`

Track both chambers independently:
```go
type Session struct {
    // Current: Outer chamber tracking
    duty Duty  // Pump duty cycle
    
    // NEW: Inner chamber tracking
    innerDuty Duty
    innerLevel float64  // Current inner chamber intensity (0.0-1.0)
}

// Add methods for inner chamber control
func (s *Session) SetIntensity(level float64) {
    // Outer shell intensity
    s.exec.Execute(Action{
        Type: ActionSetIntensity,
        Params: map[string]interface{}{"level": level},
    })
}

func (s *Session) SetInnerIntensity(level float64) {
    // Clitoral cylinder intensity
    s.innerLevel = level
    s.exec.Execute(Action{
        Type: ActionSetInnerIntensity,  // NEW
        Params: map[string]interface{}{"level": level},
    })
}

func (s *Session) PulseInner(intensity float64, duration time.Duration) {
    s.exec.Execute(Action{
        Type: ActionInnerPulse,  // NEW
        Params: map[string]interface{}{
            "intensity": intensity,
            "duration_ms": duration.Milliseconds(),
        },
    })
}
```

### 7. Executor Updates

**File**: `harness/executor.go`

Add new action types:
```go
const (
    ActionSetIntensity      = "set_intensity"      // Outer shell
    ActionSetInnerIntensity = "set_inner_intensity" // Clitoral cylinder (NEW)
    ActionPulse             = "pulse"              // Outer
    ActionInnerPulse        = "inner_pulse"        // Inner (NEW)
    ActionEndSession        = "end_session"
)

func (e *Executor) Execute(a Action) Result {
    switch a.Type {
    case ActionSetIntensity:
        return e.setIntensity(a)
    case ActionSetInnerIntensity:  // NEW
        return e.setInnerIntensity(a)
    case ActionPulse:
        return e.pulse(a)
    case ActionInnerPulse:  // NEW
        return e.innerPulse(a)
    // ... other cases
    }
}

func (e *Executor) setInnerIntensity(a Action) Result {
    level := num(a.Params, "level")
    if err := e.machine.SetInnerVacuumValve(level > 0); err != nil {
        return Result{OK: false, Detail: err.Error()}
    }
    return Result{OK: true, Detail: fmt.Sprintf("Inner intensity: %.2f", level)}
}

func (e *Executor) innerPulse(a Action) Result {
    intensity := num(a.Params, "intensity")
    duration := time.Duration(num(a.Params, "duration_ms")) * time.Millisecond
    
    // Apply pulse to inner chamber
    if err := e.machine.SetInnerVacuumValve(true); err != nil {
        return Result{OK: false, Detail: err.Error()}
    }
    time.Sleep(duration)
    if err := e.machine.SetInnerVacuumValve(false); err != nil {
        return Result{OK: false, Detail: err.Error()}
    }
    
    return Result{OK: true, Detail: fmt.Sprintf("Inner pulse: %.2f for %v", intensity, duration)}
}
```

### 8. Game Configuration

**File**: `game/gamedirector.go`

Add dual-chamber support:
```go
type GameConfig struct {
    // Current fields...
    
    // NEW: Dual-chamber settings
    InnerIntensityScale float64  // 0.0-1.0 multiplier for inner chamber
    OuterIntensityScale float64  // 0.0-1.0 multiplier for outer chamber
    SyncChambers        bool     // Link both chambers together
}

// Default config
func DefaultGameConfig() GameConfig {
    return GameConfig{
        // Current defaults...
        
        InnerIntensityScale: 1.0,
        OuterIntensityScale: 1.0,
        SyncChambers:        false,
    }
}

// Preset configurations
func GetGameConfigPreset(presetName string) GameConfig {
    switch presetName {
    case "dual_chamber_tease":
        return GameConfig{
            GameType:           TypeEdgeTraining,
            InnerIntensityScale: 0.4,
            OuterIntensityScale: 0.6,
            SyncChambers:       false,
        }
    case "sync_chambers":
        return GameConfig{
            GameType:           TypeEdgeTraining,
            InnerIntensityScale: 1.0,
            OuterIntensityScale: 1.0,
            SyncChambers:       true,
        }
    }
}
```

---

## ⚙️ Dual-Chamber Game Modes

### Mode 1: Independent Control
```go
// Outer: 30 mmHg (hold cup in place)
session.SetIntensity(0.3)  // Outer shell

// Inner: 45 mmHg (stimulation)
session.SetInnerIntensity(0.45) // Clitoral cylinder
```

### Mode 2: Synchronized
```go
// Both chambers at same intensity
session.SetIntensity(0.40)
session.SetInnerIntensity(0.40)
```

### Mode 3: Inverse (Tease)
```go
// Outer: High (hold tight)
session.SetIntensity(0.60)

// Inner: Low (gentle stimulation)
session.SetInnerIntensity(0.20)
```

### Mode 4: Alternating
```go
// Pulse outer while holding inner steady
session.Pulse(0.8, 1*time.Second)  // Outer pulse
// Inner stays at steady 30 mmHg (0.3)
```

### Mode 5: Wave Pattern
```go
// Outer: Steady hold
session.SetIntensity(0.40)

// Inner: Wave pattern (0.2 → 0.4 → 0.2)
for i := 0; i < 5; i++ {
    session.SetInnerIntensity(0.2)
    time.Sleep(2 * time.Second)
    session.SetInnerIntensity(0.4)
    time.Sleep(2 * time.Second)
}
```

---

## 🛡️ Safety Considerations

### Priority Rules
1. **Outer Chamber Priority**: If outer seal fails → **VENT BOTH chambers immediately**
2. **Independent Limits**: Each chamber has its own max pressure
   - Outer: 75 mmHg (anti-detachment)
   - Inner: 50 mmHg (stimulation)
3. **Emergency Stop**: Must vent both chambers
4. **Sensor Failure**: If sensor fails, default to safe state (vent)

### Safety Monitor Logic
```go
func (s *Supervisor) checkSafety() {
    // Check outer chamber (anti-detachment)
    outerOK := s.checkOuterSeal()
    
    // Check inner chamber (pressure limit)
    innerOK := s.checkInnerPressure()
    
    // If ANY check fails, vent both
    if !outerOK || !innerOK {
        s.VentAll()
        return false
    }
    
    return true
}

func (s *Supervisor) VentAll() {
    s.VentOuter()
    s.VentInner()
}
```

---

## 🎯 Anti-Detachment Integration

### How It Works

1. **Outer chamber** is used **primarily for anti-detachment**
2. **Inner chamber** is for **stimulation/engorgement**
3. **If outer seal fails** → Both chambers vent (safety first)
4. **If inner pressure too high** → Only inner vents (outer stays sealed)

### Current Anti-Detachment Monitor
The existing monitor in `safety/antidetachment.go` already:
- Monitors outer chamber pressure
- Detects seal failures
- Triggers emergency vent

**With dual chambers**, it needs to:
1. Monitor **both** chambers independently
2. Vent **both** on outer seal failure
3. Vent **only inner** on inner pressure violation

---

## 📊 Pressure Reference Table

| Pressure | mmHg | Purpose | Notes |
|----------|------|---------|-------|
| 10 | 10 | Very light | Barely noticeable |
| 25 | 25 | Light | Gentle stimulation |
| **30** | **30** | **Min operating** | Minimum for engorgement |
| 40 | 40 | Medium | Good stimulation |
| **50** | **50** | **Max stimulation** | Maximum for inner chamber |
| 60 | 60 | Strong | Outer chamber hold |
| **75** | **75** | **Max outer** | Anti-detachment limit |
| 100 | 100 | Hardware max | Never applied to skin |
| 200 | 200 | Shell test | Empty cup only |

---

## 🔌 Hardware Wiring (Option A: Single Pump + Valves)

```
+5V/+12V Power Supply
    │
    ├── Vacuum Pump (12V)
    │   │
    │   ├── Solenoid Valve 1 (Outer Shell)
    │   │       │
    │   │       ├── Vacuum Line → Outer Shell Port
    │   │       └── Vent Line → Atmosphere
    │   │
    │   └── Solenoid Valve 2 (Clitoral Cylinder)
    │           │
    │           ├── Vacuum Line → Clitoral Cylinder Port
    │           └── Vent Line → Atmosphere
    │
    ├── Pressure Sensor 1 (MCP3008 Channel 0) → Outer Shell
    └── Pressure Sensor 2 (MCP3008 Channel 1) → Clitoral Cylinder

Microcontroller (ODROID/RPi)
    ├── GPIO → Solenoid Valve 1 Control
    ├── GPIO → Solenoid Valve 2 Control
    ├── SPI → MCP3008 ADC
    └── PWM → Vacuum Pump Control (optional)
```

---

## 🚀 Quick Start: Software-Only Testing

If you want to **test the logic without hardware changes**:

### 1. Create Fake Dual-Chamber Actuator

```go
// File: harness/fake_dual_actuator.go
package harness

import "log"

type DualFakeActuator struct {
    outerLevel float64
    innerLevel float64
}

func NewDualFakeActuator() *DualFakeActuator {
    return &DualFakeActuator{}
}

func (d *DualFakeActuator) SetIntensity(level float64) error {
    d.outerLevel = level
    log.Printf("[DRY-RUN] Outer chamber: %.2f", level)
    return nil
}

func (d *DualFakeActuator) SetInnerIntensity(level float64) error {
    d.innerLevel = level
    log.Printf("[DRY-RUN] Inner chamber: %.2f", level)
    return nil
}

func (d *DualFakeActuator) Pulse(intensity float64, duration time.Duration) error {
    log.Printf("[DRY-RUN] Outer pulse: %.2f for %v", intensity, duration)
    return nil
}

func (d *DualFakeActuator) InnerPulse(intensity float64, duration time.Duration) error {
    log.Printf("[DRY-RUN] Inner pulse: %.2f for %v", intensity, duration)
    return nil
}

func (d *DualFakeActuator) SafeState() error {
    d.outerLevel = 0
    d.innerLevel = 0
    log.Println("[DRY-RUN] Both chambers vented")
    return nil
}

func (d *DualFakeActuator) SetOuterVacuumValve(open bool) error {
    log.Printf("[DRY-RUN] Outer vacuum valve: %v", open)
    return nil
}

func (d *DualFakeActuator) SetOuterVentValve(open bool) error {
    log.Printf("[DRY-RUN] Outer vent valve: %v", open)
    return nil
}

func (d *DualFakeActuator) SetInnerVacuumValve(open bool) error {
    log.Printf("[DRY-RUN] Inner vacuum valve: %v", open)
    return nil
}

func (d *DualFakeActuator) SetInnerVentValve(open bool) error {
    log.Printf("[DRY-RUN] Inner vent valve: %v", open)
    return nil
}

func (d *DualFakeActuator) GetOuterPressure() (float64, error) {
    return d.outerLevel * 75.0, nil // Simulate 0-75 mmHg
}

func (d *DualFakeActuator) GetInnerPressure() (float64, error) {
    return d.innerLevel * 50.0, nil // Simulate 0-50 mmHg
}
```

### 2. Test Dual-Chamber Session

```go
// Create session with dual-chamber actuator
actuator := NewDualFakeActuator()
session := harness.NewSession("test", "edge training", game.Game{}, client, actuator, "")

// Set outer chamber to hold cup
session.SetIntensity(0.4)  // ~30 mmHg

// Set inner chamber for stimulation
session.SetInnerIntensity(0.6)  // ~30 mmHg

// Pulse inner chamber
session.PulseInner(0.8, 2*time.Second)  // ~40 mmHg pulse
```

---

## 📁 Files to Modify Summary

| File | Change Type | Lines Changed | Priority |
|------|-------------|---------------|----------|
| `hardware/actuator/actuator.go` | Add interface | ~10 | High |
| `machine/actuator_machine.go` | Add methods | ~30 | High |
| `hardware/adc/reader.go` | Add channel | ~3 | High |
| `safety/antidetachment.go` | Add inner monitoring | ~40 | **Critical** |
| `safety/safetyguardian.go` | Add inner limits | ~25 | **Critical** |
| `harness/session.go` | Add inner tracking | ~20 | High |
| `harness/executor.go` | Add actions | ~25 | High |
| `game/gamedirector.go` | Add config | ~15 | Medium |

**Total**: ~170 lines of code changes

---

## ✅ Implementation Checklist

### Phase 1: Software Abstraction (No Hardware)
- [ ] Create dual-chamber hardware interface
- [ ] Implement fake dual-chamber actuator for testing
- [ ] Update executor to handle inner chamber actions
- [ ] Update session to track both chambers
- [ ] Test logic in dry-run mode

### Phase 2: Safety System
- [ ] Update anti-detachment monitor for both chambers
- [ ] Add inner chamber pressure limits to guardian
- [ ] Ensure both chambers vent on emergency stop
- [ ] Add tests for dual-chamber safety scenarios

### Phase 3: Hardware Integration
- [ ] Add second solenoid valve
- [ ] Add second pressure sensor (or multiplex existing)
- [ ] Wire valves to clitoral cylinder port
- [ ] Update actuator_machine.go with real hardware

### Phase 4: Game Modes
- [ ] Add dual-chamber game presets
- [ ] Implement synchronization logic
- [ ] Add independent control patterns
- [ ] Add alternating/tease patterns

---

## 💡 Key Design Decisions

### 1. **Outer Chamber = Anti-Detachment**
- Primary purpose: Hold cup in place
- Secondary purpose: Gentle stimulation
- **Safety**: If this fails, **BOTH chambers must vent**

### 2. **Inner Chamber = Stimulation**
- Primary purpose: Clitoral stimulation/engorgement
- **Safety**: Independent limits (max 50 mmHg)

### 3. **Independent Control**
- Each chamber can have different:
  - Pressure levels
  - Pulse patterns
  - Duration
  - Safety limits

### 4. **Synchronization Option**
- Allow linking both chambers for traditional single-circuit behavior
- Useful for compatibility with existing games

---

*Generated: Dual-chamber vacuum cup implementation guide for anti-detachment + stimulation control*