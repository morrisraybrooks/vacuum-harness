package safety

import (
	"testing"

	"github.com/morris/vacuum-agents/core"
)

func vetoGuardian(t *testing.T) *SafetyGuardianAgent {
	t.Helper()
	a := NewSafetyGuardianAgent()
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	return a
}

// VetAction began with "Always allow rewards", which returned approved before
// the emergency stop was checked, before the TENS amplitude limit, before the
// duration limit, and before the critical-state check.
//
// A reward is not a different kind of electricity. The consequence library
// ships reward_tens_gentle: a TENS shock, category reward, intensity 10.0,
// against a MaxTensAmplitude of 0.9. Flagged as a reward, nothing looked at it.
func TestARewardCannotExceedTheTensAmplitudeLimit(t *testing.T) {
	a := vetoGuardian(t)

	resp := a.VetAction(VetoRequest{
		RequestID: "r1",
		AgentID:   "consequence_director",
		Action:    "tens_shock",
		Intensity: 10.0,
		IsReward:  true,
	})
	if !resp.Vetoed {
		t.Fatalf("a reward TENS at 10.0 against a 0.9 limit was approved: %q", resp.Reason)
	}
	t.Logf("vetoed: %s", resp.Reason)
}

// Nothing actuates while the machine is stopped. Not even a reward.
func TestNothingIsAllowedWhileTheEmergencyStopIsLatched(t *testing.T) {
	a := vetoGuardian(t)
	a.SetHardwareCallbacks(nil, nil, nil, nil, nil,
		func(r EmergencyStopReason) bool { return true })

	if !a.TriggerEmergencyStop(EStopSafetyViolation) {
		t.Fatal("could not latch the emergency stop")
	}

	for _, isReward := range []bool{false, true} {
		resp := a.VetAction(VetoRequest{
			RequestID: "r2",
			Action:    "pleasure_burst",
			Intensity: 0.1,
			IsReward:  isReward,
		})
		if !resp.Vetoed {
			t.Errorf("IsReward=%v: an action was approved while the machine was in emergency stop: %q",
				isReward, resp.Reason)
		}
	}
}

// Do not over-correct: a reward inside the limits, with nothing wrong, is
// still allowed. The guardian is a brake, not a wall.
func TestASafeRewardIsStillAllowed(t *testing.T) {
	a := vetoGuardian(t)

	resp := a.VetAction(VetoRequest{
		RequestID:  "r3",
		Action:     "tens_shock",
		Intensity:  0.4,
		DurationMs: 500,
		IsReward:   true,
	})
	if resp.Vetoed {
		t.Fatalf("a safe reward was vetoed: %q", resp.Reason)
	}
}

// And the same for a punishment inside the limits.
func TestASafePunishmentIsStillAllowed(t *testing.T) {
	a := vetoGuardian(t)

	resp := a.VetAction(VetoRequest{
		RequestID:  "r4",
		Action:     "tens_shock",
		Intensity:  0.4,
		DurationMs: 500,
		IsReward:   false,
	})
	if resp.Vetoed {
		t.Fatalf("a safe punishment was vetoed: %q", resp.Reason)
	}
}
