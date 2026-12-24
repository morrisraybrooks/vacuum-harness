package safety

import (
	"testing"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/hardware/adc"
)

func guardianWithPressure(t *testing.T, mmHg float64) (*SafetyGuardianAgent, *bool) {
	t.Helper()
	a := NewSafetyGuardianAgent()
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	stopped := false
	a.SetHardwareCallbacks(
		func() float64 { return mmHg },
		func() float64 { return 0 },
		func() float64 { return 25 },
		func() float64 { return 0 },
		func() int { return 0 },
		func(r EmergencyStopReason) bool { stopped = true; return true },
	)
	return a, &stopped
}

// A pressure channel pinned at the rail returns -1.0. That means the vacuum is
// AT OR ABOVE 78.8 mmHg - past the 78.0 mmHg emergency stop - and the sensor
// can no longer measure it. The adc package warns in its own doc comment that
// comparing it against a limit reads it as safely low.
//
// The guardian used to report it as "Pressure below minimum (-1.0 < 0.0)":
// maximum suction, described as not enough suction. On a machine with someone
// in it, that is the worst possible thing to get backwards.
func TestARailedSensorIsReportedAsOverVacuumNotUnder(t *testing.T) {
	railed := adc.PressureFromRaw(adc.OuterSealChannel, adc.RailRaw,
		adc.DefaultSlopeMmHgPerVolt, adc.DefaultOffsetMmHg)
	if railed >= 0 {
		t.Fatalf("expected the rail sentinel to be negative, got %.2f", railed)
	}

	a, _ := guardianWithPressure(t, railed)

	violated, value, desc := a.checkPressureLimit()
	if !violated {
		t.Fatal("a railed sensor was not flagged at all")
	}
	if value != railed {
		t.Errorf("value = %.2f, want the raw sentinel %.2f", value, railed)
	}
	if containsFold(desc, "below minimum") {
		t.Errorf("a railed sensor is described as under-vacuum: %q", desc)
	}
	if !containsFold(desc, "sensor") && !containsFold(desc, "rail") {
		t.Errorf("the description does not say the sensor is railed: %q", desc)
	}

	// And it must be graded at the top, so StopOnCritical fires.
	if sev := a.determineSeverity(CheckPressureLimit, value); sev != core.SafetyCritical {
		t.Errorf("a railed sensor graded %v, want CRITICAL", sev)
	}
}

// core.SafetyCritical is 0 and core.SafetyNone is 4: lower is worse. Every
// comparison in performSafetyChecks was written ">=", which is true for
// everything, so every violation - SafetyNone included - triggered an
// emergency stop, and a CRITICAL violation was the only one that did not
// notify.
func TestSeverityComparisonsTreatLowerAsWorse(t *testing.T) {
	cases := []struct {
		level      core.SafetyLevel
		wantEStop  bool
		wantNotify bool
	}{
		{core.SafetyCritical, true, true},
		{core.SafetyHigh, false, true},
		{core.SafetyMedium, false, false},
		{core.SafetyLow, false, false},
		{core.SafetyNone, false, false},
	}
	for _, c := range cases {
		if got := isAtLeastAsSevere(c.level, core.SafetyCritical); got != c.wantEStop {
			t.Errorf("%v: e-stops = %v, want %v", c.level, got, c.wantEStop)
		}
		if got := isAtLeastAsSevere(c.level, core.SafetyHigh); got != c.wantNotify {
			t.Errorf("%v: notifies = %v, want %v", c.level, got, c.wantNotify)
		}
	}
}

// An ordinary over-vacuum reading, just past the ceiling, must not be graded
// critical: that is what the ladder is for.
func TestAMildOverVacuumIsNotCritical(t *testing.T) {
	a, _ := guardianWithPressure(t, 71.0)
	violated, value, _ := a.checkPressureLimit()
	if !violated {
		t.Fatal("71 mmHg did not trip the 70 mmHg ceiling")
	}
	if sev := a.determineSeverity(CheckPressureLimit, value); sev == core.SafetyCritical {
		t.Error("71 mmHg against a 70 mmHg limit was graded CRITICAL; the ladder is doing nothing")
	}
}

func containsFold(s, sub string) bool {
	return len(s) >= len(sub) && (indexFold(s, sub) >= 0)
}

func indexFold(s, sub string) int {
	lower := func(b byte) byte {
		if b >= 'A' && b <= 'Z' {
			return b + 32
		}
		return b
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		ok := true
		for j := 0; j < len(sub); j++ {
			if lower(s[i+j]) != lower(sub[j]) {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}
