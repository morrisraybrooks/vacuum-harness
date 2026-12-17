// Package config owns the harness's one configuration file.
//
// The file is organised by the tabs and groups of the Qt settings panel at
// /home/morris/apps/src/gui/SettingsPanel.cpp, not by the Go agent structs.
// The settings page is a port of that panel, so a config file shaped
// differently from the page it serves would need a translation layer for no
// reason.
//
// Every pressure in this package is mmHg. The harness previously carried
// both mbar and mmHg, and the two disagreed about what was safe.
package config

import (
	"bytes"
	"fmt"
	"io"
	"os"

	"gopkg.in/yaml.v3"
)

// Config is the whole file. One field per tab of the settings panel.
type Config struct {
	Safety      SafetyTab      `yaml:"safety"`
	Calibration CalibrationTab `yaml:"calibration"`
	Arousal     ArousalTab     `yaml:"arousal"`
	Milking     MilkingTab     `yaml:"milking"`
	Hardware    HardwareTab    `yaml:"hardware"`
	Display     DisplayTab     `yaml:"display"`
	Diagnostics DiagnosticsTab `yaml:"diagnostics"`

	// Clamped records what the floor refused on load. It is not part of the
	// file: Save uses it to write the operator's original request back
	// instead of laundering the clamped value into their choice. Without
	// this, a settings page that saves an unrelated change would quietly
	// rewrite a safety number and the refusal would vanish on next boot.
	Clamped []Clamp `yaml:"-" json:"clamped,omitempty"`
}

// SafetyTab is the Safety tab. Its ceilings are clamped to safety/limits on
// load; see clamp.go.
type SafetyTab struct {
	PressureLimits PressureLimits `yaml:"pressure_limits"`
	SafetyFeatures SafetyFeatures `yaml:"safety_features"`
}

// PressureLimits is the Pressure Limits group.
//
// MaxPressureMmHg, MaxVacuumMmHg and MinPressureMmHg are the numbers the
// SafetyGuardian checks against. WarningThresholdMmHg and
// AntiDetachmentThresholdMmHg are clamped and stored but NOT yet read by any
// check: they are scaffolding for the slice that builds those checks. They
// are labelled here rather than left to look enforced, because a setting
// that appears to work and does nothing is this layer's stated anti-goal.
type PressureLimits struct {
	MaxPressureMmHg             float64 `yaml:"max_pressure_mmhg"`
	MaxVacuumMmHg               float64 `yaml:"max_vacuum_mmhg"`
	WarningThresholdMmHg        float64 `yaml:"warning_threshold_mmhg"`
	AntiDetachmentThresholdMmHg float64 `yaml:"anti_detachment_threshold_mmhg"`
	MinPressureMmHg             float64 `yaml:"min_pressure_mmhg"`
}

// SafetyFeatures is the Safety Features group: the checkboxes.
type SafetyFeatures struct {
	EmergencyStopEnabled   bool `yaml:"emergency_stop_enabled"`
	OverpressureProtection bool `yaml:"overpressure_protection"`
	AutoShutdownOnError    bool `yaml:"auto_shutdown_on_error"`
	StopOnCritical         bool `yaml:"stop_on_critical"`
	CheckIntervalMs        int  `yaml:"check_interval_ms"` // restart required
}

// CalibrationTab is the Calibration tab.
type CalibrationTab struct {
	SensorSettings SensorSettings `yaml:"sensor_settings"`
}

// SensorSettings is the Sensor Settings group.
type SensorSettings struct {
	SensorTimeoutMs  int     `yaml:"sensor_timeout_ms"`  // restart required
	MonitoringRateHz int     `yaml:"monitoring_rate_hz"` // restart required
	ZeroOffsetMmHg   float64 `yaml:"zero_offset_mmhg"`
}

// ArousalTab is the Arousal Thresholds tab.
type ArousalTab struct {
	Thresholds ArousalThresholds `yaml:"thresholds"`
}

// ArousalThresholds is the Arousal Thresholds group. A fraction of 1.0.
type ArousalThresholds struct {
	PlateauLevel  float64 `yaml:"plateau_level"`
	EdgeLevel     float64 `yaml:"edge_level"`
	CriticalLevel float64 `yaml:"critical_level"`
}

// MilkingTab is the Milking Mode tab.
type MilkingTab struct {
	SessionConfiguration MilkingSession `yaml:"session_configuration"`
}

// MilkingSession is the Milking Session Configuration group.
type MilkingSession struct {
	SessionDurationMs int     `yaml:"session_duration_ms"`
	Intensity         float64 `yaml:"intensity"`
}

// HardwareTab is the Hardware tab.
//
// Thermal lives here, not under Safety: it guards the machine's own
// internals against overheating, not body contact, so it takes no tissue
// floor and is not clamped.
type HardwareTab struct {
	Thermal ThermalLimits `yaml:"thermal"`
}

// ThermalLimits is the machine's internal temperature limit.
//
// Nothing feeds this yet. There is no temperature sensor in hardware/ or in
// the C++, so the figure here has no source behind it. On a Pi 4 the SoC
// throttles around 80-85 C, which is worth knowing for whoever wires it.
type ThermalLimits struct {
	MaxInternalTemperatureC float64 `yaml:"max_internal_temperature_c"`
}

// DisplayTab is the Display tab. Font and theme are not cosmetic here: the
// operator has low vision.
type DisplayTab struct {
	FontSettings  FontSettings  `yaml:"font_settings"`
	ThemeSettings ThemeSettings `yaml:"theme_settings"`
}

// FontSettings is the Font Settings group.
type FontSettings struct {
	NormalPointSize int     `yaml:"normal_point_size"`
	LargePointSize  int     `yaml:"large_point_size"`
	UIScale         float64 `yaml:"ui_scale"`
}

// ThemeSettings is the Theme Settings group.
type ThemeSettings struct {
	Theme string `yaml:"theme"` // light | dark | high_contrast
}

// DiagnosticsTab is the Diagnostics tab.
type DiagnosticsTab struct {
	Logging LoggingSettings `yaml:"logging"`
}

// LoggingSettings is the logging group.
type LoggingSettings struct {
	Level  string `yaml:"level"` // debug | info | warn | error
	ToFile bool   `yaml:"to_file"`
}

// Clamp records one safety ceiling that the file asked for and the floor
// refused. The json tags are what GET /api/v1/status serves.
type Clamp struct {
	Field     string  `json:"field" yaml:"field"`
	Requested float64 `json:"requested" yaml:"requested"`
	Applied   float64 `json:"applied" yaml:"applied"`
	Limit     string  `json:"limit" yaml:"limit"`
}

// Load reads the config at path, clamps its safety ceilings to the floor and
// returns the clamps it had to make.
//
// An absent file means defaults and no error: a fresh machine must boot. A
// present but unreadable or unparseable file is an error, because that is a
// typo the operator has to see rather than a silent fall back to defaults.
//
// Loading never rewrites the file. An out-of-range request stays on disk so
// the settings page can show what was asked for and refused.
func Load(path string) (Config, []Clamp, error) {
	c := Default()

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, nil, nil
	}
	if err != nil {
		return Config{}, nil, fmt.Errorf("reading config %s: %w", path, err)
	}

	// Decode over the defaults, so a key absent from the file keeps its
	// floor-compliant default rather than Go's zero value. A zero ceiling
	// would make every reading an overpressure.
	//
	// KnownFields(true) because the same overlay that rescues an omitted key
	// would otherwise hide a typo: an operator who means to lower a ceiling
	// and misspells the key would silently get the default back. A misspelled
	// key is a typo the operator has to see.
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && err != io.EOF {
		return Config{}, nil, fmt.Errorf("parsing config %s: %w", path, err)
	}

	clamps := c.ClampToFloor()
	c.Clamped = clamps
	return c, clamps, nil
}

// Save writes the config to path.
//
// A value the floor refused is written back as the operator asked for it, not
// as the clamped figure. The file is their intent; the clamp is ours, and it
// is reported through the API rather than smuggled into their file.
func (c Config) Save(path string) error {
	for _, cl := range c.Clamped {
		c.restoreRequested(cl)
	}
	c.Clamped = nil

	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("encoding config: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("writing config %s: %w", path, err)
	}
	return nil
}

// restoreRequested puts one refused value back as it was asked for, so Save
// does not rewrite the operator's file with our clamp.
func (c *Config) restoreRequested(cl Clamp) {
	switch cl.Field {
	case "safety.pressure_limits.max_pressure_mmhg":
		c.Safety.PressureLimits.MaxPressureMmHg = cl.Requested
	case "safety.pressure_limits.max_vacuum_mmhg":
		c.Safety.PressureLimits.MaxVacuumMmHg = cl.Requested
	case "safety.pressure_limits.warning_threshold_mmhg":
		c.Safety.PressureLimits.WarningThresholdMmHg = cl.Requested
	case "safety.pressure_limits.anti_detachment_threshold_mmhg":
		c.Safety.PressureLimits.AntiDetachmentThresholdMmHg = cl.Requested
	case "safety.pressure_limits.min_pressure_mmhg":
		c.Safety.PressureLimits.MinPressureMmHg = cl.Requested
	case "safety.safety_features.check_interval_ms":
		c.Safety.SafetyFeatures.CheckIntervalMs = int(cl.Requested)
	case "calibration.sensor_settings.monitoring_rate_hz":
		c.Calibration.SensorSettings.MonitoringRateHz = int(cl.Requested)
	case "calibration.sensor_settings.sensor_timeout_ms":
		c.Calibration.SensorSettings.SensorTimeoutMs = int(cl.Requested)
	}
}
