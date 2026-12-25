// Package harness - Preset vacuum patterns for the medical vacuum device.
//
// This file defines preset vacuum patterns that can be run on demand.
// Patterns support two zones:
//   - Zone1: Outer lips
//   - Zone2: Clitoris
//   - ZoneBoth: Both zones simultaneously
//
// Patterns consist of steps that define vacuum sequences:
//   - Hold: Constant intensity
//   - RampUp: Gradually increase intensity
//   - RampDown: Gradually decrease intensity
//   - Pulse: Short bursts at frequency
//   - Rest: Zero intensity (vent)
//   - Alternate: Switch between zones
package harness

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Zone represents which vacuum zone(s) the pattern targets
type Zone string

const (
	// Zone1 targets the outer lips
	Zone1 Zone = "zone1"
	// Zone2 targets the clitoris
	Zone2 Zone = "zone2"
	// ZoneBoth targets both zones simultaneously
	ZoneBoth Zone = "both"
)

// StepType defines the type of vacuum action
type StepType string

const (
	// StepHold maintains constant intensity
	StepHold StepType = "hold"
	// StepRampUp gradually increases intensity
	StepRampUp StepType = "ramp_up"
	// StepRampDown gradually decreases intensity
	StepRampDown StepType = "ramp_down"
	// StepPulse creates short bursts at a frequency
	StepPulse StepType = "pulse"
	// StepRest sets zero intensity (vents)
	StepRest StepType = "rest"
	// StepAlternate switches between zones
	StepAlternate StepType = "alternate"
)

// CurveType defines the interpolation curve for ramps
type CurveType string

const (
	// CurveLinear is a straight line (constant rate)
	CurveLinear CurveType = "linear"
	// CurveEaseIn starts slow, ends fast
	CurveEaseIn CurveType = "ease_in"
	// CurveEaseOut starts fast, ends slow
	CurveEaseOut CurveType = "ease_out"
	// CurveEaseInOut starts and ends slow
	CurveEaseInOut CurveType = "ease_in_out"
	// CurveSine is a smooth sine wave
	CurveSine CurveType = "sine"
)

// Step defines a single action within a pattern
type Step struct {
	// Type of step: hold, ramp_up, ramp_down, pulse, rest, alternate
	Type StepType `json:"type"`
	
	// Intensity for this step (0.0-1.0)
	// For hold, pulse, rest: the intensity to maintain
	// For ramp: the starting intensity
	Intensity float64 `json:"intensity"`
	
	// Duration this step runs
	Duration time.Duration `json:"duration"`
	
	// For ramp steps: target intensity to reach
	TargetIntensity float64 `json:"target_intensity,omitempty"`
	
	// For ramp steps: interpolation curve
	Curve CurveType `json:"curve,omitempty"`
	
	// For alternate steps: which zone to switch to
	// For pulse steps: the zone to apply pulses to
	Zone Zone `json:"zone,omitempty"`
	
	// For pulse steps: frequency in Hz
	Frequency float64 `json:"frequency,omitempty"`
	
	// Optional display label for this step
	Label string `json:"label,omitempty"`
}

// Pattern defines a preset vacuum sequence that can be run on demand
type Pattern struct {
	// Identification
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	
	// Target zone(s)
	Zone Zone `json:"zone"`
	
	// Pattern definition: sequence of steps
	Steps []Step `json:"steps"`
	
	// Metadata
	Category   string `json:"category"`
	Color      string `json:"color,omitempty"`
	Icon       string `json:"icon,omitempty"`
	IsAdvanced bool   `json:"is_advanced,omitempty"`
	
	// Safety defaults
	MaxIntensity  float64       `json:"max_intensity,omitempty"`
	MaxContinuous time.Duration  `json:"max_continuous,omitempty"`
	MinDuration   time.Duration  `json:"min_duration,omitempty"`
	MaxDuration   time.Duration  `json:"max_duration,omitempty"`
	RequiresSafeword bool `json:"requires_safeword,omitempty"`
}

// Patterns is the built-in catalog of preset vacuum patterns
var Patterns = []Pattern{
	// ============ WARMUP PATTERNS ============
	{
		ID:          "gentle-warmup",
		Name:        "Gentle Warmup",
		Description: "Slow, gradual increase to mild suction for comfortable entry",
		Zone:        ZoneBoth,
		Category:    "warmup",
		Color:       "#4CAF50",
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.3, Duration: 30 * time.Second, Curve: CurveEaseIn},
			{Type: StepHold, Intensity: 0.3, Duration: 60 * time.Second},
		},
		MinDuration: 90 * time.Second,
		MaxIntensity: 0.3,
	},
	{
		ID:          "medium-warmup",
		Name:        "Medium Warmup",
		Description: "Gradual increase to moderate suction",
		Zone:        ZoneBoth,
		Category:    "warmup",
		Color:       "#8BC34A",
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.5, Duration: 45 * time.Second, Curve: CurveEaseIn},
			{Type: StepHold, Intensity: 0.5, Duration: 30 * time.Second},
		},
		MinDuration: 75 * time.Second,
		MaxIntensity: 0.5,
	},

	// ============ SUSTAINED PATTERNS ============
	{
		ID:          "sustained-mild",
		Name:        "Sustained Mild",
		Description: "Steady mild suction for extended periods",
		Zone:        ZoneBoth,
		Category:    "sustained",
		Color:       "#2196F3",
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.4, Duration: 20 * time.Second},
			{Type: StepHold, Intensity: 0.4, Duration: 5 * time.Minute},
			{Type: StepRampDown, Intensity: 0.4, TargetIntensity: 0.0, Duration: 20 * time.Second},
		},
		MinDuration: 5*time.Minute + 40*time.Second,
		MaxIntensity:  0.4,
		MaxContinuous: 10 * time.Minute,
	},
	{
		ID:          "sustained-moderate",
		Name:        "Sustained Moderate",
		Description: "Steady moderate suction for swelling",
		Zone:        ZoneBoth,
		Category:    "sustained",
		Color:       "#03A9F4",
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.6, Duration: 30 * time.Second},
			{Type: StepHold, Intensity: 0.6, Duration: 10 * time.Minute},
			{Type: StepRampDown, Intensity: 0.6, TargetIntensity: 0.0, Duration: 30 * time.Second},
		},
		MinDuration: 10*time.Minute + 1*time.Minute,
		MaxIntensity:  0.6,
		MaxContinuous: 15 * time.Minute,
	},
	{
		ID:          "clitoral-engorge",
		Name:        "Clitoral Engorge",
		Description: "Sustained suction focused on clitoral zone for maximum engorgement",
		Zone:        Zone2,
		Category:    "sustained",
		Color:       "#9C27B0",
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.65, Duration: 45 * time.Second, Curve: CurveEaseInOut},
			{Type: StepHold, Intensity: 0.65, Duration: 8 * time.Minute},
			{Type: StepRampDown, Intensity: 0.65, TargetIntensity: 0.0, Duration: 45 * time.Second},
		},
		MinDuration: 8*time.Minute + 90*time.Second,
		MaxIntensity:  0.65,
		MaxContinuous: 15 * time.Minute,
	},

	// ============ PULSE PATTERNS ============
	{
		ID:          "soft-pulse",
		Name:        "Soft Pulse",
		Description: "Gentle pulsing for arousal building",
		Zone:        ZoneBoth,
		Category:    "pulse",
		Color:       "#FF9800",
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.4, Duration: 15 * time.Second},
			{Type: StepPulse, Intensity: 0.4, Duration: 200 * time.Millisecond, Frequency: 8.0, Zone: ZoneBoth},
			{Type: StepHold, Intensity: 0.4, Duration: 5 * time.Minute},
			{Type: StepRampDown, Intensity: 0.4, TargetIntensity: 0.0, Duration: 15 * time.Second},
		},
		MinDuration: 5*time.Minute + 30*time.Second,
		MaxIntensity: 0.4,
	},
	{
		ID:          "intense-pulse",
		Name:        "Intense Pulse",
		Description: "Strong pulsing for intense stimulation",
		Zone:        ZoneBoth,
		Category:    "pulse",
		Color:       "#FF5722",
		IsAdvanced:  true,
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.7, Duration: 20 * time.Second},
			{Type: StepPulse, Intensity: 0.7, Duration: 150 * time.Millisecond, Frequency: 10.0, Zone: ZoneBoth},
			{Type: StepHold, Intensity: 0.7, Duration: 3 * time.Minute},
			{Type: StepRampDown, Intensity: 0.7, TargetIntensity: 0.0, Duration: 20 * time.Second},
		},
		MinDuration: 3*time.Minute + 40*time.Second,
		MaxIntensity: 0.7,
	},

	// ============ EDGE/AROUSAL PATTERNS ============
	{
		ID:          "edge-builder",
		Name:        "Edge Builder",
		Description: "Pattern designed to bring to the edge and maintain",
		Zone:        ZoneBoth,
		Category:    "edging",
		Color:       "#E91E63",
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.5, Duration: 30 * time.Second},
			{Type: StepHold, Intensity: 0.5, Duration: 2 * time.Minute},
			{Type: StepRampUp, Intensity: 0.5, TargetIntensity: 0.75, Duration: 20 * time.Second},
			{Type: StepHold, Intensity: 0.75, Duration: 1 * time.Minute},
			{Type: StepRampDown, Intensity: 0.75, TargetIntensity: 0.5, Duration: 15 * time.Second},
			{Type: StepHold, Intensity: 0.5, Duration: 2 * time.Minute},
			{Type: StepRampDown, Intensity: 0.5, TargetIntensity: 0.0, Duration: 20 * time.Second},
		},
		MinDuration: 7*time.Minute + 30*time.Second,
		MaxIntensity: 0.75,
	},
	{
		ID:          "waves-of-pleasure",
		Name:        "Waves of Pleasure",
		Description: "Oscillating intensity for sustained arousal",
		Zone:        ZoneBoth,
		Category:    "edging",
		Color:       "#FF4081",
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.4, Duration: 20 * time.Second},
			{Type: StepRampUp, Intensity: 0.4, TargetIntensity: 0.7, Duration: 15 * time.Second},
			{Type: StepRampDown, Intensity: 0.7, TargetIntensity: 0.4, Duration: 15 * time.Second},
			{Type: StepRampDown, Intensity: 0.4, TargetIntensity: 0.2, Duration: 10 * time.Second},
			{Type: StepRampUp, Intensity: 0.2, TargetIntensity: 0.5, Duration: 15 * time.Second},
			{Type: StepRampUp, Intensity: 0.5, TargetIntensity: 0.75, Duration: 15 * time.Second},
			{Type: StepRampDown, Intensity: 0.75, TargetIntensity: 0.5, Duration: 15 * time.Second},
			{Type: StepRampDown, Intensity: 0.5, TargetIntensity: 0.0, Duration: 20 * time.Second},
		},
		MinDuration: 2*time.Minute + 50*time.Second,
		MaxIntensity: 0.75,
	},

	// ============ ZONE-SPECIFIC PATTERNS ============
	{
		ID:          "outer-lips-focus",
		Name:        "Outer Lips Focus",
		Description: "Targeted suction on outer lips only",
		Zone:        Zone1,
		Category:    "zone-specific",
		Color:       "#795548",
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.55, Duration: 25 * time.Second},
			{Type: StepHold, Intensity: 0.55, Duration: 10 * time.Minute, Zone: Zone1},
			{Type: StepRampDown, Intensity: 0.55, TargetIntensity: 0.0, Duration: 25 * time.Second, Zone: Zone1},
		},
		MinDuration: 10*time.Minute + 50*time.Second,
		MaxIntensity: 0.55,
	},
	{
		ID:          "clitoris-focus",
		Name:        "Clitoris Focus",
		Description: "Targeted suction on clitoris for maximum sensitivity",
		Zone:        Zone2,
		Category:    "zone-specific",
		Color:       "#9C27B0",
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.6, Duration: 30 * time.Second},
			{Type: StepHold, Intensity: 0.6, Duration: 8 * time.Minute, Zone: Zone2},
			{Type: StepRampDown, Intensity: 0.6, TargetIntensity: 0.0, Duration: 30 * time.Second, Zone: Zone2},
		},
		MinDuration: 8*time.Minute + 1*time.Minute,
		MaxIntensity: 0.6,
	},
	{
		ID:          "alternating-zones",
		Name:        "Alternating Zones",
		Description: "Switch between outer lips and clitoris zones",
		Zone:        ZoneBoth,
		Category:    "zone-specific",
		Color:       "#607D8B",
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.5, Duration: 20 * time.Second, Zone: Zone1},
			{Type: StepHold, Intensity: 0.5, Duration: 2 * time.Minute, Zone: Zone1},
			{Type: StepRampDown, Intensity: 0.5, TargetIntensity: 0.0, Duration: 10 * time.Second, Zone: Zone1},
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.55, Duration: 20 * time.Second, Zone: Zone2},
			{Type: StepHold, Intensity: 0.55, Duration: 2 * time.Minute, Zone: Zone2},
			{Type: StepRampDown, Intensity: 0.55, TargetIntensity: 0.0, Duration: 10 * time.Second, Zone: Zone2},
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.5, Duration: 20 * time.Second, Zone: Zone1},
			{Type: StepHold, Intensity: 0.5, Duration: 1 * time.Minute, Zone: Zone1},
			{Type: StepRampDown, Intensity: 0.5, TargetIntensity: 0.0, Duration: 20 * time.Second, Zone: Zone1},
		},
		MinDuration: 7*time.Minute + 10*time.Second,
		MaxIntensity: 0.55,
	},

	// ============ COOLDOWN PATTERNS ============
	{
		ID:          "gentle-cooldown",
		Name:        "Gentle Cooldown",
		Description: "Slow release for comfortable finish",
		Zone:        ZoneBoth,
		Category:    "cooldown",
		Color:       "#4CAF50",
		Steps: []Step{
			{Type: StepRampDown, Intensity: 1.0, TargetIntensity: 0.3, Duration: 45 * time.Second, Curve: CurveEaseOut},
			{Type: StepRampDown, Intensity: 0.3, TargetIntensity: 0.0, Duration: 45 * time.Second, Curve: CurveEaseOut},
		},
		MinDuration: 90 * time.Second,
		MaxIntensity: 1.0,
	},
	{
		ID:          "quick-release",
		Name:        "Quick Release",
		Description: "Immediate vent for safety or interruption",
		Zone:        ZoneBoth,
		Category:    "cooldown",
		Color:       "#F44336",
		Steps: []Step{
			{Type: StepRampDown, Intensity: 1.0, TargetIntensity: 0.0, Duration: 5 * time.Second},
			{Type: StepRest, Duration: 5 * time.Second},
		},
		MinDuration: 10 * time.Second,
		MaxIntensity: 1.0,
	},

	// ============ ADVANCED/INTENSE PATTERNS ============
	{
		ID:          "orgasm-trigger",
		Name:        "Orgasm Trigger",
		Description: "High intensity pattern - USE WITH CAUTION",
		Zone:        ZoneBoth,
		Category:    "intense",
		Color:       "#F44336",
		IsAdvanced:  true,
		RequiresSafeword: true,
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.8, Duration: 45 * time.Second},
			{Type: StepHold, Intensity: 0.8, Duration: 2 * time.Minute},
			{Type: StepRampUp, Intensity: 0.8, TargetIntensity: 0.9, Duration: 15 * time.Second},
			{Type: StepHold, Intensity: 0.9, Duration: 30 * time.Second},
			{Type: StepPulse, Intensity: 0.9, Duration: 100 * time.Millisecond, Frequency: 12.0},
			{Type: StepHold, Intensity: 0.9, Duration: 30 * time.Second},
			{Type: StepRampDown, Intensity: 0.9, TargetIntensity: 0.0, Duration: 45 * time.Second},
		},
		MinDuration: 4*time.Minute + 45*time.Second,
		MaxIntensity:  0.9,
		MaxContinuous: 5 * time.Minute,
	},
	{
		ID:          "ruination",
		Name:        "Ruination",
		Description: "Build to edge then abrupt stop - denial pattern",
		Zone:        ZoneBoth,
		Category:    "intense",
		Color:       "#673AB7",
		IsAdvanced:  true,
		Steps: []Step{
			{Type: StepRampUp, Intensity: 0.0, TargetIntensity: 0.75, Duration: 60 * time.Second},
			{Type: StepHold, Intensity: 0.75, Duration: 3 * time.Minute},
			{Type: StepRampDown, Intensity: 0.75, TargetIntensity: 0.0, Duration: 3 * time.Second},
			{Type: StepRest, Duration: 30 * time.Second},
		},
		MinDuration: 3*time.Minute + 33*time.Second,
		MaxIntensity:  0.75,
		MaxContinuous: 5 * time.Minute,
	},
}

// PatternByID returns a pattern by its ID, or nil if not found
func PatternByID(id string) *Pattern {
	for i := range Patterns {
		if Patterns[i].ID == id {
			return &Patterns[i]
		}
	}
	return nil
}

// PatternsByCategory returns all patterns in a given category
func PatternsByCategory(category string) []Pattern {
	var result []Pattern
	for _, p := range Patterns {
		if p.Category == category {
			result = append(result, p)
		}
	}
	return result
}

// Categories returns all unique pattern categories in sorted order
func Categories() []string {
	seen := make(map[string]bool)
	var result []string
	for _, p := range Patterns {
		if !seen[p.Category] {
			seen[p.Category] = true
			result = append(result, p.Category)
		}
	}
	// Simple bubble sort for small list
	for i := 0; i < len(result); i++ {
		for j := i + 1; j < len(result); j++ {
			if result[i] > result[j] {
				result[i], result[j] = result[j], result[i]
			}
		}
	}
	return result
}

// ValidatePattern checks if a pattern is valid
func ValidatePattern(p Pattern) error {
	if p.ID == "" {
		return errors.New("pattern ID cannot be empty")
	}
	if p.Name == "" {
		return errors.New("pattern name cannot be empty")
	}
	if len(p.Steps) == 0 {
		return errors.New("pattern must have at least one step")
	}

	// Validate zone
	if p.Zone != Zone1 && p.Zone != Zone2 && p.Zone != ZoneBoth {
		return fmt.Errorf("invalid zone: %s", p.Zone)
	}

	// Validate each step
	for i, step := range p.Steps {
		if err := ValidateStep(step); err != nil {
			return fmt.Errorf("step %d: %w", i, err)
		}
	}

	// Validate intensity limits
	for _, step := range p.Steps {
		if step.Intensity < 0 || step.Intensity > 1.0 {
			return fmt.Errorf("step intensity %.2f out of range 0..1", step.Intensity)
		}
		if step.TargetIntensity < 0 || step.TargetIntensity > 1.0 {
			return fmt.Errorf("step target intensity %.2f out of range 0..1", step.TargetIntensity)
		}

		// Check against pattern max
		if p.MaxIntensity > 0 {
			if step.Intensity > p.MaxIntensity {
				return fmt.Errorf("step intensity %.2f exceeds pattern max %.2f", step.Intensity, p.MaxIntensity)
			}
			if step.TargetIntensity > p.MaxIntensity {
				return fmt.Errorf("step target intensity %.2f exceeds pattern max %.2f", step.TargetIntensity, p.MaxIntensity)
			}
		}
	}

	return nil
}

// ValidateStep checks if a step is valid
func ValidateStep(s Step) error {
	if s.Duration <= 0 {
		return errors.New("step duration must be positive")
	}

	switch s.Type {
	case StepHold, StepPulse, StepRest, StepAlternate:
		// Intensity required for hold, pulse, alternate
		if s.Type == StepHold || s.Type == StepPulse || s.Type == StepAlternate {
			if s.Intensity < 0 || s.Intensity > 1.0 {
				return errors.New("intensity must be 0..1")
			}
		}
		if s.Type == StepPulse && s.Frequency <= 0 {
			return errors.New("pulse frequency must be positive")
		}

	case StepRampUp, StepRampDown:
		if s.Intensity < 0 || s.Intensity > 1.0 {
			return errors.New("start intensity must be 0..1")
		}
		if s.TargetIntensity < 0 || s.TargetIntensity > 1.0 {
			return errors.New("target intensity must be 0..1")
		}

	default:
		return fmt.Errorf("unknown step type: %s", s.Type)
	}

	// Validate zone if present
	if s.Zone != "" && s.Zone != Zone1 && s.Zone != Zone2 && s.Zone != ZoneBoth {
		return fmt.Errorf("invalid step zone: %s", s.Zone)
	}

	return nil
}

// TotalDuration calculates the total duration of a pattern
func (p Pattern) TotalDuration() time.Duration {
	var total time.Duration
	for _, step := range p.Steps {
		total += step.Duration
	}
	return total
}

// GetMaxIntensity returns the maximum intensity in the pattern
func (p Pattern) GetMaxIntensity() float64 {
	var max float64
	for _, step := range p.Steps {
		if step.Intensity > max {
			max = step.Intensity
		}
		if step.TargetIntensity > max {
			max = step.TargetIntensity
		}
	}
	return max
}

// ApplyCurve applies the selected curve to a progress value (0.0-1.0)
func ApplyCurve(progress float64, curve CurveType) float64 {
	// Clamp progress to 0..1
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}

	switch curve {
	case CurveLinear:
		return progress
	case CurveEaseIn:
		return progress * progress
	case CurveEaseOut:
		return 1.0 - (1.0-progress)*(1.0-progress)
	case CurveEaseInOut:
		if progress < 0.5 {
			return 2 * progress * progress
		}
		return 1.0 - 2*(1.0-progress)*(1.0-progress)
	case CurveSine:
		return 0.5 * (1.0 - math.Cos(progress*math.Pi))
	default:
		return progress
	}
}
