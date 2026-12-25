# TENS Control System - Implementation Guide

**Purpose**: Add TENS (Transcutaneous Electrical Nerve Stimulation) / E-Stim (Electrical Stimulation) support to the vacuum harness for erotic pleasure applications. This guide provides complete software implementation for integrating TENS hardware with the existing vacuum system.

**Safety Warning**: TENS/E-Stim involves electrical current applied to the body. Improper implementation can cause injury or death. Consult electrical engineers and medical professionals before implementing.

---

## Table of Contents

1. [Hardware Interface Design](#1-hardware-interface-design)
2. [Machine TENS Support](#2-machine-tens-support)
3. [Fake TENS for Testing](#3-fake-tens-for-testing)
4. [Executor Integration](#4-executor-integration)
5. [TENS Pattern Library](#5-tens-pattern-library)
6. [Dynamic TENS Patterns](#6-dynamic-tens-patterns)
7. [TENS Consequence Integration](#7-tens-consequence-integration)
8. [Game Configuration Integration](#8-game-configuration-integration)
9. [Safety Integration](#9-safety-integration)
10. [Action Types](#10-action-types)
11. [Implementation Checklist](#implementation-checklist)

---

## 1. Hardware Interface Design

**File**: `hardware/tens/tens.go`

```go
// Package tens provides TENS (Transcutaneous Electrical Nerve Stimulation)
// hardware control for erotic pleasure applications.
package tens

import (
	"errors"
	"time"
)

// Safety limits - IMPORTANT: These must be hardware-enforced
const (
	// MaxCurrentMilliAmps is the absolute maximum current allowed
	// For erotic use: typically 0-100mA, but hardware should limit to safe levels
	MaxCurrentMilliAmps = 100.0

	// MaxPulseWidthMicroseconds is the maximum pulse width
	// Typical range: 100-500μs for erotic stimulation
	MaxPulseWidthMicroseconds = 500

	// MinFrequencyHz is the minimum frequency
	// Below 2Hz feels like individual pulses
	MinFrequencyHz = 2.0

	// MaxFrequencyHz is the maximum frequency
	// Above 100Hz starts to feel like continuous vibration
	MaxFrequencyHz = 100.0

	// MaxDurationPerSession is the maximum continuous session duration
	// Safety: Limit to prevent overexposure
	MaxDurationPerSession = 30 * time.Minute
)

// TENSConfig represents the configuration for TENS stimulation
type TENSConfig struct {
	// Intensity in mA (0.0 to MaxCurrentMilliAmps)
	IntensityMilliAmps float64 `json:"intensity_ma"`

	// Frequency in Hz (MinFrequencyHz to MaxFrequencyHz)
	FrequencyHz float64 `json:"frequency_hz"`

	// PulseWidth in microseconds (100-500μs typical)
	PulseWidthMicroseconds int `json:"pulse_width_us"`

	// Duration of stimulation
	Duration time.Duration `json:"duration_ms"`

	// Channel selection (for multi-channel devices)
	Channels []int `json:"channels"`
}

// Validate checks if the configuration is within safe limits
func (c TENSConfig) Validate() error {
	if c.IntensityMilliAmps < 0 || c.IntensityMilliAmps > MaxCurrentMilliAmps {
		return errors.New("intensity out of safe range")
	}
	if c.FrequencyHz < MinFrequencyHz || c.FrequencyHz > MaxFrequencyHz {
		return errors.New("frequency out of safe range")
	}
	if c.PulseWidthMicroseconds < 100 || c.PulseWidthMicroseconds > MaxPulseWidthMicroseconds {
		return errors.New("pulse width out of safe range")
	}
	if c.Duration > MaxDurationPerSession {
		return errors.New("duration exceeds maximum session length")
	}
	return nil
}

// TENS interface for hardware control
type TENS interface {
	// Stimulate applies TENS with the given configuration
	Stimulate(config TENSConfig) error

	// Stop immediately stops all stimulation
	Stop() error

	// GetStatus returns current status
	GetStatus() (isActive bool, currentConfig TENSConfig)

	// Close releases resources
	Close() error
}
```

---

## 2. Machine TENS Support

**File**: `machine/actuator_machine.go` (additions)

```go
package machine

import (
	// ... existing imports ...
	"github.com/morris/vacuum-agents/hardware/tens"
)

type ActuatorMachine struct {
	// ... existing fields ...

	// tens is the TENS hardware controller, nil if not available
	tens tens.TENS
}

// OpenWithTENS opens the machine with TENS support
func OpenWithTENS(chipPath, spiDevice string, speedHz int, tensDevice string) (*ActuatorMachine, adc.Reader, error) {
	m, reader, err := OpenWithSensor(chipPath, spiDevice, speedHz)
	if err != nil {
		return nil, nil, err
	}

	// Open TENS device
	t, err := tens.Open(tensDevice)
	if err != nil {
		// TENS is optional - return machine without it
		log.Printf("TENS device not available: %v", err)
		return m, reader, nil
	}

	m.tens = t
	return m, reader, nil
}

// Tens implements the Machine interface for TENS stimulation
func (m *ActuatorMachine) Tens(intensity float64, d time.Duration) error {
	// If no TENS hardware, return not implemented
	if m.tens == nil {
		return harness.ErrNotImplemented
	}

	// Convert intensity (0-1) to mA
	// 0.0 = 0mA, 1.0 = MaxCurrentMilliAmps
	intensityMA := intensity * tens.MaxCurrentMilliAmps

	// Create default TENS config for erotic stimulation
	// These are safe defaults - can be customized per game
	config := tens.TENSConfig{
		IntensityMilliAmps:    intensityMA,
		FrequencyHz:            15.0,  // Good starting frequency for pleasure
		PulseWidthMicroseconds: 200,  // Good starting pulse width
		Duration:               d,
		Channels:               []int{0, 1}, // Both channels
	}

	// Validate configuration
	if err := config.Validate(); err != nil {
		return err
	}

	// Apply stimulation
	return m.tens.Stimulate(config)
}

// HasTENS reports whether TENS hardware is available
func (m *ActuatorMachine) HasTENS() bool {
	return m.tens != nil
}
```

---

## 3. Fake TENS for Testing

**File**: `hardware/tens/fake_tens.go`

```go
package tens

import (
	"log"
	"sync"
	"time"
)

// FakeTENS is a software-only TENS implementation for testing
type FakeTENS struct {
	mu          sync.Mutex
	current     TENSConfig
	isActive    bool
	stimulations []TENSConfig
}

// Open creates a new fake TENS device
func Open(devicePath string) (TENS, error) {
	// In real implementation, this would open the actual hardware
	log.Printf("TENS: Opening fake device at %s", devicePath)
	return &FakeTENS{}, nil
}

// Stimulate simulates TENS stimulation
func (f *FakeTENS) Stimulate(config TENSConfig) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := config.Validate(); err != nil {
		return err
	}

	f.current = config
	f.isActive = true
	f.stimulations = append(f.stimulations, config)

	log.Printf("TENS: Stimulating at %.1fmA, %.1fHz, %dμs for %v",
		config.IntensityMilliAmps,
		config.FrequencyHz,
		config.PulseWidthMicroseconds,
		config.Duration)

	// Simulate stimulation duration
	go func() {
		time.Sleep(config.Duration)
		f.mu.Lock()
		f.isActive = false
		f.mu.Unlock()
		log.Printf("TENS: Stimulation complete")
	}()

	return nil
}

// Stop stops stimulation
func (f *FakeTENS) Stop() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.isActive = false
	log.Println("TENS: Stopped")
	return nil
}

// GetStatus returns current status
func (f *FakeTENS) GetStatus() (bool, TENSConfig) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.isActive, f.current
}

// Close closes the device
func (f *FakeTENS) Close() error {
	f.Stop()
	return nil
}
```

---

## 4. Executor Integration

**File**: `harness/executor_hw.go` (modifications)

```go
// Execute validates the action, then performs it on the Machine.
func (e *HardwareExecutor) Execute(a Action) Result {
	r := Result{Action: a, Live: true, At: time.Now()}

	// Shape/range check first — never hand a malformed action to hardware.
	if err := validate(a); err != nil {
		r.OK = false
		r.Detail = err.Error()
		e.record(r)
		return r
	}

	var err error
	switch a.Type {
	case ActionSetIntensity:
		err = e.m.SetIntensity(num(a.Params, "level"))
	case ActionPulse:
		err = e.m.Pulse(num(a.Params, "intensity"), msDur(a.Params, "duration_ms"))
	case ActionTens:
		// TENS action with configurable parameters
		err = e.m.Tens(
			num(a.Params, "intensity"),
			msDur(a.Params, "duration_ms"),
		)
		// For advanced TENS, we could add:
		// - frequency: num(a.Params, "frequency_hz")
		// - pulse_width: num(a.Params, "pulse_width_us")
	case ActionSetPattern:
		err = e.m.SetPattern(str(a.Params, "pattern"))
	case ActionSpeak:
		err = e.m.Speak(str(a.Params, "text"))
	// ... rest of cases
	}

	// ... rest of function
}
```

---

## 5. TENS Pattern Library

**File**: `harness/tens_patterns.go`

```go
package harness

import (
	"time"
	"github.com/morris/vacuum-agents/hardware/tens"
)

// TENSPattern defines a TENS stimulation pattern
type TENSPattern struct {
	Name        string
	Description string
	Config      tens.TENSConfig
	Category    string // "tease", "edge", "reward", "punishment", "orgasm"
}

// Predefined TENS patterns for erotic stimulation
var TENSPatterns = map[string]TENSPattern{
	// ========== TEASING PATTERNS ==========
	"tease_gentle": {
		Name:        "Gentle Tease",
		Description: "Subtle tingling to build anticipation",
		Config: tens.TENSConfig{
			IntensityMilliAmps:    10.0,
			FrequencyHz:            5.0,
			PulseWidthMicroseconds: 150,
			Duration:               0, // Continuous until stopped
			Channels:               []int{0, 1},
		},
		Category: "tease",
	},

	"tease_tingles": {
		Name:        "Tingling Tease",
		Description: "Light, playful sensation",
		Config: tens.TENSConfig{
			IntensityMilliAmps:    15.0,
			FrequencyHz:            8.0,
			PulseWidthMicroseconds: 180,
			Duration:               0,
			Channels:               []int{0, 1},
		},
		Category: "tease",
	},

	// ========== EDGE PATTERNS ==========
	"edge_build": {
		Name:        "Edge Builder",
		Description: "Ramping intensity to push toward orgasm",
		Config: tens.TENSConfig{
			IntensityMilliAmps:    30.0,
			FrequencyHz:            12.0,
			PulseWidthMicroseconds: 200,
			Duration:               0,
			Channels:               []int{0, 1},
		},
		Category: "edge",
	},

	"edge_peak": {
		Name:        "Edge Peak",
		Description: "Maximum sensation just before orgasm",
		Config: tens.TENSConfig{
			IntensityMilliAmps:    45.0,
			FrequencyHz:            15.0,
			PulseWidthMicroseconds: 250,
			Duration:               0,
			Channels:               []int{0, 1},
		},
		Category: "edge",
	},

	// ========== REWARD PATTERNS ==========
	"reward_pulse": {
		Name:        "Reward Pulse",
		Description: "Pleasurable pulse for good behavior",
		Config: tens.TENSConfig{
			IntensityMilliAmps:    25.0,
			FrequencyHz:            10.0,
			PulseWidthMicroseconds: 200,
			Duration:               2 * time.Second,
			Channels:               []int{0, 1},
		},
		Category: "reward",
	},

	"reward_surge": {
		Name:        "Reward Surge",
		Description: "Strong pleasure reward",
		Config: tens.TENSConfig{
			IntensityMilliAmps:    40.0,
			FrequencyHz:            15.0,
			PulseWidthMicroseconds: 250,
			Duration:               5 * time.Second,
			Channels:               []int{0, 1},
		},
		Category: "reward",
	},

	// ========== PUNISHMENT PATTERNS ==========
	"punishment_shock": {
		Name:        "Punishment Shock",
		Description: "Sharp, unpleasant sensation",
		Config: tens.TENSConfig{
			IntensityMilliAmps:    35.0,
			FrequencyHz:            50.0,  // Higher frequency = more uncomfortable
			PulseWidthMicroseconds: 100,  // Shorter pulse = sharper
			Duration:               1 * time.Second,
			Channels:               []int{0, 1},
		},
		Category: "punishment",
	},

	"punishment_sting": {
		Name:        "Sting",
		Description: "Brief, sharp sting",
		Config: tens.TENSConfig{
			IntensityMilliAmps:    40.0,
			FrequencyHz:            80.0,
			PulseWidthMicroseconds: 80,
			Duration:               500 * time.Millisecond,
			Channels:               []int{0, 1},
		},
		Category: "punishment",
	},

	// ========== ORGASM PATTERNS ==========
	"orgasm_trigger": {
		Name:        "Orgasm Trigger",
		Description: "Designed to push over the edge into orgasm",
		Config: tens.TENSConfig{
			IntensityMilliAmps:    50.0,
			FrequencyHz:            20.0,
			PulseWidthMicroseconds: 300,
			Duration:               10 * time.Second,
			Channels:               []int{0, 1},
		},
		Category: "orgasm",
	},

	"orgasm_intense": {
		Name:        "Intense Orgasm",
		Description: "Strong stimulation for powerful orgasm",
		Config: tens.TENSConfig{
			IntensityMilliAmps:    60.0,
			FrequencyHz:            25.0,
			PulseWidthMicroseconds: 350,
			Duration:               15 * time.Second,
			Channels:               []int{0, 1},
		},
		Category: "orgasm",
	},

	"orgasm_ruination": {
		Name:        "Ruinous Orgasm",
		Description: "For forced/ruin orgasms",
		Config: tens.TENSConfig{
			IntensityMilliAmps:    70.0,
			FrequencyHz:            30.0,
			PulseWidthMicroseconds: 400,
			Duration:               20 * time.Second,
			Channels:               []int{0, 1},
		},
		Category: "orgasm",
	},
}

// GetTENSPattern returns a pattern by name
func GetTENSPattern(name string) (TENSPattern, bool) {
	pattern, ok := TENSPatterns[name]
	return pattern, ok
}

// TENSPatternsByCategory returns all patterns in a category
func TENSPatternsByCategory(category string) []TENSPattern {
	var patterns []TENSPattern
	for _, p := range TENSPatterns {
		if p.Category == category {
			patterns = append(patterns, p)
		}
	}
	return patterns
}
```

---

## 6. Dynamic TENS Patterns

**File**: `harness/tens_dynamic.go`

```go
package harness

import (
	"math"
	"math/rand"
	"time"
	"github.com/morris/vacuum-agents/hardware/tens"
)

// TENSDynamicPattern defines a pattern that changes over time
type TENSDynamicPattern struct {
	Name        string
	Description string
	Duration    time.Duration
	// Function that returns TENS config at a given time
	PatternFunc func(elapsed time.Duration, total time.Duration) tens.TENSConfig
}

// Ramp up intensity over time
func RampUpPattern(maxIntensity float64) TENSDynamicPattern {
	return TENSDynamicPattern{
		Name:        "Ramp Up",
		Description: "Intensity gradually increases",
		Duration:    30 * time.Second,
		PatternFunc: func(elapsed, total time.Duration) tens.TENSConfig {
			progress := float64(elapsed) / float64(total)
			return tens.TENSConfig{
				IntensityMilliAmps: maxIntensity * progress,
				FrequencyHz:        15.0,
				PulseWidthMicroseconds: 200,
				Duration:           time.Millisecond * 100, // Each pulse
				Channels:           []int{0, 1},
			}
		},
	}
}

// Sinusoidal pattern (waves of intensity)
func SinusoidalPattern(baseIntensity, amplitude, frequency float64) TENSDynamicPattern {
	return TENSDynamicPattern{
		Name:        "Sinusoidal Wave",
		Description: "Intensity follows a sine wave",
		Duration:    60 * time.Second,
		PatternFunc: func(elapsed, total time.Duration) tens.TENSConfig {
			// Sine wave: amplitude * sin(2π * frequency * elapsed)
			omega := 2 * math.Pi * frequency / float64(total.Seconds())
			intensity := baseIntensity + amplitude*math.Sin(omega*float64(elapsed.Seconds()))
			return tens.TENSConfig{
				IntensityMilliAmps: intensity,
				FrequencyHz:        12.0,
				PulseWidthMicroseconds: 200,
				Duration:           time.Millisecond * 100,
				Channels:           []int{0, 1},
			}
		},
	}
}

// Random tease pattern
func RandomTeasePattern(maxIntensity float64) TENSDynamicPattern {
	return TENSDynamicPattern{
		Name:        "Random Tease",
		Description: "Random intensity variations",
		Duration:    120 * time.Second,
		PatternFunc: func(elapsed, total time.Duration) tens.TENSConfig {
			// Random intensity between 10-80% of max
			intensity := 0.1 + 0.7*rand.Float64()
			return tens.TENSConfig{
				IntensityMilliAmps: intensity * maxIntensity,
				FrequencyHz:        8 + 7*rand.Float64(), // 8-15 Hz
				PulseWidthMicroseconds: 150 + int(100*rand.Float64()), // 150-250 μs
				Duration:           time.Millisecond * (100 + 500*rand.Float64()), // 100-600ms
				Channels:           []int{0, 1},
			}
		},
	}
}
```

---

## 7. TENS Consequence Integration

**File**: `game/consequencedirector.go` (additions)

```go
// Add new consequence types
const (
	// Existing types...
	TypeTensGentle      ConsequenceType = "tens_gentle"
	TypeTensTease       ConsequenceType = "tens_tease"
	TypeTensEdge        ConsequenceType = "tens_edge"
	TypeTensReward      ConsequenceType = "tens_reward"
	TypeTensPunishment  ConsequenceType = "tens_punishment"
	TypeTensOrgasm      ConsequenceType = "tens_orgasm"
	TypeTensPattern     ConsequenceType = "tens_pattern" // Custom pattern
)

// Predefined TENS consequences
func DefaultTENSConsequences() []Consequence {
	return []Consequence{
		// Gentle TENS
		{
			ID:          "tens_gentle_tease",
			Name:        "Gentle Tingle",
			Description: "Subtle TENS stimulation for teasing",
			Category:    CategoryReward,
			Type:        TypeTensGentle,
			Style:       StyleLeniant,
			Severity:    SeverityLow,
			Intensity:   0.2, // 20% of max
			DurationMs:  3000,
			GameTypes:   []string{string(TypeEdgeTraining), string(TypeDenial), string(TypeTeasing)},
		},

		// Tease TENS
		{
			ID:          "tens_playful_tease",
			Name:        "Playful Tingles",
			Description: "Light TENS to keep you on edge",
			Category:    CategoryNeutral,
			Type:        TypeTensTease,
			Style:       StyleRandom,
			Severity:    SeverityLow,
			Intensity:   0.3, // 30% of max
			DurationMs:  5000,
			GameTypes:   []string{string(TypeEdgeTraining), string(TypeDenial)},
		},

		// Edge TENS
		{
			ID:          "tens_edge_push",
			Name:        "Edge Push",
			Description: "TENS to push you closer to orgasm",
			Category:    CategoryPunishment, // Used as punishment for not edging properly
			Type:        TypeTensEdge,
			Style:       StyleEscalating,
			Severity:    SeverityMedium,
			Intensity:   0.5, // 50% of max
			DurationMs:  8000,
			GameTypes:   []string{string(TypeEdgeTraining)},
		},

		// Reward TENS
		{
			ID:          "tens_pleasure_reward",
			Name:        "Pleasure Pulse",
			Description: "Rewarding TENS for good behavior",
			Category:    CategoryReward,
			Type:        TypeTensReward,
			Style:       StyleLeniant,
			Severity:    SeverityLow,
			Intensity:   0.4, // 40% of max
			DurationMs:  4000,
			GameTypes:   []string{string(TypeEdgeTraining), string(TypeOrgasmControl)},
		},

		// Punishment TENS
		{
			ID:          "tens_sharp_punishment",
			Name:        "Sharp Sting",
			Description: "Unpleasant TENS for violations",
			Category:    CategoryPunishment,
			Type:        TypeTensPunishment,
			Style:       StyleStrict,
			Severity:    SeverityHigh,
			Intensity:   0.7, // 70% of max
			DurationMs:  1500,
			CooldownMs:  10000,
			GameTypes:   []string{string(TypeEdgeTraining), string(TypeDenial), string(TypeOrgasmControl)},
		},

		// Orgasm TENS
		{
			ID:          "tens_orgasm_trigger",
			Name:        "Orgasm Trigger",
			Description: "TENS designed to induce orgasm",
			Category:    CategoryReward,
			Type:        TypeTensOrgasm,
			Style:       StylePsychological,
			Severity:    SeverityHigh,
			Intensity:   0.8, // 80% of max
			DurationMs:  12000,
			GameTypes:   []string{string(TypeRuination), string(TypeMultipleOrgasm)},
		},
	}
}
```

---

## 8. Game Configuration Integration

**File**: `game/gamedirector.go` (additions)

```go
// Add to GameConfig
type GameConfig struct {
	// ... existing fields ...

	// TENS settings
	TENSEnabled        bool     `json:"tensEnabled"`
	TENSMaxIntensity   float64  `json:"tensMaxIntensity"`    // 0.0-1.0
	TENSPattern        string   `json:"tensPattern"`         // Pattern name
	TENSIntensityScale float64  `json:"tensIntensityScale"` // Scale factor for TENS

	// TENS + Vacuum coordination
	VacuumTENS_Ratio float64 `json:"vacuumTensRatio"` // How TENS intensity relates to vacuum
}

// Update DefaultGameConfig
func DefaultGameConfig() GameConfig {
	return GameConfig{
		// ... existing defaults ...

		TENSEnabled:        false, // Disabled by default for safety
		TENSMaxIntensity:   0.7,  // 70% max intensity
		TENSPattern:        "tease_gentle",
		TENSIntensityScale: 1.0,
		VacuumTENS_Ratio:   0.5,  // TENS at 50% when vacuum at 100%
	}
}

// Update presets to include TENS
func GetGameConfigPreset(presetName string) GameConfig {
	presetName = strings.ToLower(presetName)

	switch presetName {
	case "edgetraining", "edge_training":
		return GameConfig{
			// ... existing fields ...
			TENSEnabled:      true,
			TENSMaxIntensity: 0.6,
			TENSPattern:      "edge_build",
		}
	case "ruination", "ruin":
		return GameConfig{
			// ... existing fields ...
			TENSEnabled:      true,
			TENSMaxIntensity: 0.8,
			TENSPattern:      "orgasm_trigger",
		}
	// ... other presets
	default:
		return DefaultGameConfig()
	}
}
```

---

## 9. Safety Integration

**File**: `safety/safetyguardian.go` (additions)

```go
// Add to SafetyConfig
type SafetyConfig struct {
	// ... existing fields ...

	// TENS safety limits
	TENSEnabled            bool    `json:"tensEnabled"`
	TEMSMaxIntensity      float64 `json:"tensMaxIntensity"`      // Absolute max (0.0-1.0)
	TEMSMaxDuration       int64   `json:"tensMaxDurationMs"`     // Max per session
	TEMSCooldown          int64   `json:"tensCooldownMs"`         // Min rest between stimulations
	TENSSessionLimit      int64   `json:"tensSessionLimitMs"`   // Max total TENS time per session
}

// Add to SafetyGuardianAgent
type SafetyGuardianAgent struct {
	// ... existing fields ...

	// TENS monitoring
	tensActive        bool
	tensStartTime     time.Time
	tensTotalTime     time.Duration
	tensLastStimTime  time.Time
}

// Add TENS safety checks
func (a *SafetyGuardianAgent) checkTENSLimits(intensity float64, duration time.Duration) (bool, string) {
	// Check if TENS is enabled
	if !a.config.TENSEnabled {
		return false, "TENS is disabled in safety configuration"
	}

	// Check intensity limit
	if intensity > a.config.TEMSMaxIntensity {
		return false, fmt.Sprintf("TENS intensity %.2f exceeds maximum %.2f", intensity, a.config.TEMSMaxIntensity)
	}

	// Check duration limit
	if duration > time.Duration(a.config.TEMSMaxDuration)*time.Millisecond {
		return false, fmt.Sprintf("TENS duration %v exceeds maximum %v", duration, time.Duration(a.config.TEMSMaxDuration)*time.Millisecond)
	}

	// Check cooldown
	if time.Since(a.tensLastStimTime) < time.Duration(a.config.TENSSCooldown)*time.Millisecond {
		remaining := a.config.TENSSCooldown*time.Millisecond - time.Since(a.tensLastStimTime)
		return false, fmt.Sprintf("TENS cooldown active, %v remaining", remaining)
	}

	// Check session limit
	if a.tensTotalTime+duration > time.Duration(a.config.TENSSessionLimit)*time.Millisecond {
		remaining := time.Duration(a.config.TENSSessionLimit)*time.Millisecond - a.tensTotalTime
		return false, fmt.Sprintf("TENS session limit reached, only %v remaining", remaining)
	}

	return true, ""
}

// Update monitor to track TENS
func (a *SafetyGuardianAgent) onTENSStart(intensity float64, duration time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.tensActive = true
	a.tensStartTime = time.Now()
	a.tensLastStimTime = time.Now()
}

// Update monitor to track TENS
func (a *SafetyGuardianAgent) onTENSEnd() {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.tensActive = false
	a.tensTotalTime += time.Since(a.tensStartTime)
}
```

---

## 10. Action Types

**File**: `core/types.go` (additions)

```go
// ActionType represents the type of action to perform
type ActionType string

const (
	// ... existing action types ...

	// TENS actions
	ActionTens           ActionType = "tens"
	ActionTensPattern    ActionType = "tens_pattern"
	ActionTensDynamic    ActionType = "tens_dynamic"
	ActionTensStop       ActionType = "tens_stop"
)

// TENSPatternAction represents a TENS pattern action
type TENSPatternAction struct {
	PatternName string
	Duration    time.Duration
	Intensity   float64 // Override pattern intensity
}
```

---

## Implementation Checklist

### Files to Create
- [ ] `hardware/tens/tens.go` - TENS hardware interface
- [ ] `hardware/tens/fake_tens.go` - Fake TENS for testing
- [ ] `harness/tens_patterns.go` - TENS pattern library
- [ ] `harness/tens_dynamic.go` - Dynamic TENS patterns

### Files to Modify
- [ ] `machine/actuator_machine.go` - Add TENS support
- [ ] `game/consequencedirector.go` - Add TENS consequences
- [ ] `game/gamedirector.go` - Add TENS config
- [ ] `safety/safetyguardian.go` - Add TENS safety checks
- [ ] `core/types.go` - Add TENS action types
- [ ] `harness/executor_hw.go` - Handle TENS actions

### Pattern Categories
- [ ] **Tease** (2 patterns) - Gentle, playful
- [ ] **Edge** (2 patterns) - Builds toward orgasm
- [ ] **Reward** (2 patterns) - Positive reinforcement
- [ ] **Punishment** (2 patterns) - Negative reinforcement
- [ ] **Orgasm** (3 patterns) - Induces orgasm

### Safety Features
- [ ] Intensity limits (0-100mA)
- [ ] Frequency limits (2-100Hz)
- [ ] Pulse width limits (100-500μs)
- [ ] Duration limits
- [ ] Cooldown periods
- [ ] Session time limits

---

## Safety Guidelines

### ⚠️ CRITICAL SAFETY NOTES

1. **Current Limits**: Never exceed 100mA for erotic stimulation
2. **Pulse Width**: Keep between 100-500μs
3. **Frequency**: Keep between 2-100Hz
4. **Duration**: Limit sessions to 30 minutes maximum
5. **Electrode Placement**: Never place electrodes near the heart
6. **Isolation**: Use proper electrical isolation to prevent ground loops
7. **Emergency Stop**: Must be able to cut power instantly
8. **User Control**: Always allow user to reduce/stop stimulation

### Safety Standards to Consider
- IEC 60601-1 (Medical electrical equipment)
- IEC 60601-2-10 (Nerve and muscle stimulators)
- UL, CE, FCC certifications (depending on region)

---

## Pattern Design Principles

### Tease Patterns
- **Intensity**: Low (10-20% of max)
- **Frequency**: Low (5-10Hz)
- **Pulse Width**: Narrow (100-200μs)
- **Purpose**: Build anticipation, maintain arousal without pushing to orgasm

### Edge Patterns
- **Intensity**: Medium (30-50% of max)
- **Frequency**: Medium (10-20Hz)
- **Pulse Width**: Medium (150-250μs)
- **Purpose**: Push user closer to orgasm, maintain edge state

### Reward Patterns
- **Intensity**: Medium (25-40% of max)
- **Frequency**: Medium (10-15Hz)
- **Pulse Width**: Medium (180-250μs)
- **Purpose**: Positive reinforcement for good behavior

### Punishment Patterns
- **Intensity**: High (35-70% of max)
- **Frequency**: High (50-80Hz) - More uncomfortable
- **Pulse Width**: Narrow (80-150μs) - Sharper sensation
- **Purpose**: Negative reinforcement, discourage violations
- **Duration**: Short (500ms-2s)

### Orgasm Patterns
- **Intensity**: High (50-80% of max)
- **Frequency**: Medium-High (20-30Hz)
- **Pulse Width**: Wide (250-400μs)
- **Duration**: Medium-Long (10-20s)
- **Purpose**: Induce orgasm, maximum pleasure

---

*Generated: TENS control system implementation guide for vacuum-harness*