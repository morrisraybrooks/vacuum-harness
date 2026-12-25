package safety

import (
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/core"
)

func readyGuardian(t *testing.T) *SafetyGuardianAgent {
	t.Helper()
	g := NewSafetyGuardianAgent()
	if err := g.Initialize(core.DefaultAgentConfig(g.GetID(), g.GetName(), g.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	return g
}

// A REGISTERED SAFETY CHECK THAT COULD NOT FIRE.
//
// checkHardwareFault was in the check table beside four real checks and read:
//
//	// This would check actual hardware status
//	// For now, return false
//	return false, 0, ""
//
// So the guardian ran five checks and reported hardware faults as "none",
// always. It failed open rather than masking the other four, but the table
// said hardware faults were covered and nothing covered them.
func TestAReportedHardwareFaultIsSeen(t *testing.T) {
	g := readyGuardian(t)
	g.SetHardwareFaultCallback(func() (bool, string) {
		return true, "ADC returned nothing on three consecutive reads"
	})

	g.performSafetyChecks()

	if g.GetSafetyState() == SafetyStateNormal {
		t.Error("a reported hardware fault left the guardian in its normal state")
	}
	var found bool
	for _, v := range g.GetViolations() {
		if v.CheckType == CheckHardwareFault {
			found = true
			if !strings.Contains(v.Description, "three consecutive reads") {
				t.Errorf("the fault's own description was lost: %q", v.Description)
			}
		}
	}
	if !found {
		t.Error("no hardware_fault violation was recorded")
	}
}

// A healthy machine must not be reported as faulty.
func TestNoHardwareFaultMeansNoViolation(t *testing.T) {
	g := readyGuardian(t)
	g.SetHardwareFaultCallback(func() (bool, string) { return false, "" })

	g.performSafetyChecks()

	for _, v := range g.GetViolations() {
		if v.CheckType == CheckHardwareFault {
			t.Errorf("a healthy machine reported a hardware fault: %q", v.Description)
		}
	}
}

// WITHOUT A SOURCE, THE CHECK MUST STAY SILENT RATHER THAN SAY "HEALTHY".
//
// This is the same rule the missing temperature sensor already follows in
// cmd/server: a fake reading that always looks healthy is how the pressure
// check came to report safe while blind.
func TestWithNoFaultSourceTheCheckDoesNotClaimHealth(t *testing.T) {
	g := readyGuardian(t)
	// No callback set at all.
	g.performSafetyChecks()

	for _, v := range g.GetViolations() {
		if v.CheckType == CheckHardwareFault {
			t.Error("the check invented a fault with no source wired")
		}
	}
	if !g.HardwareFaultMonitored() {
		return // correct: it reports that it is not monitoring
	}
	t.Error("the guardian claims to monitor hardware faults with no source wired")
}

// And it must admit when it IS monitoring, so the difference is visible.
func TestTheGuardianSaysWhenItIsMonitoringFaults(t *testing.T) {
	g := readyGuardian(t)
	if g.HardwareFaultMonitored() {
		t.Fatal("precondition: nothing is wired yet")
	}
	g.SetHardwareFaultCallback(func() (bool, string) { return false, "" })
	if !g.HardwareFaultMonitored() {
		t.Error("a fault source is wired and the guardian still says it is not monitoring")
	}
}
