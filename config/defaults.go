package config

import "github.com/morris/vacuum-agents/safety/limits"

// Default returns the shipped configuration.
//
// The safety ceilings are the floor itself, which is also what the C++
// shipped: SafetyManager.h's DEFAULT_MAX_PRESSURE is 75.0 mmHg and
// DEFAULT_WARNING_THRESHOLD is 60.0 mmHg, matching safety/limits exactly.
// The Go SafetyGuardian's old 200 mbar default was the outlier.
func Default() Config {
	return Config{
		Safety: SafetyTab{
			PressureLimits: PressureLimits{
				MaxPressureMmHg:             limits.MaxPressureStimulationMmHg,
				MaxVacuumMmHg:               limits.MaxPressureStimulationMmHg,
				WarningThresholdMmHg:        limits.WarningThresholdMmHg,
				AntiDetachmentThresholdMmHg: limits.DefaultDetachmentThresholdMmHg,
				MinPressureMmHg:             limits.MinValidPressure,
			},
			SafetyFeatures: SafetyFeatures{
				EmergencyStopEnabled:   true,
				OverpressureProtection: true,
				AutoShutdownOnError:    true,
				StopOnCritical:         true,
				CheckIntervalMs:        limits.MonitoringIntervalMs,
			},
		},
		Calibration: CalibrationTab{
			SensorSettings: SensorSettings{
				SensorTimeoutMs:  limits.SensorTimeoutMs,
				MonitoringRateHz: limits.DefaultMonitoringRateHz,
				ZeroOffsetMmHg:   0,
			},
		},
		Arousal: ArousalTab{
			Thresholds: ArousalThresholds{
				PlateauLevel:  0.6,
				EdgeLevel:     0.85,
				CriticalLevel: 0.95,
			},
		},
		Milking: MilkingTab{
			SessionConfiguration: MilkingSession{
				SessionDurationMs: 600000,
				Intensity:         0.5,
			},
		},
		Hardware: HardwareTab{
			Thermal: ThermalLimits{
				// Carried over from the old MaxTemperatureC. Nothing reads it
				// yet; see ThermalLimits.
				MaxInternalTemperatureC: 80.0,
			},
		},
		Display: DisplayTab{
			FontSettings: FontSettings{
				NormalPointSize: 14,
				LargePointSize:  20,
				UIScale:         1.0,
			},
			ThemeSettings: ThemeSettings{
				Theme: "light",
			},
		},
		Diagnostics: DiagnosticsTab{
			Logging: LoggingSettings{
				Level:  "info",
				ToFile: false,
			},
		},
	}
}
