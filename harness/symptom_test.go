package harness

import "testing"

// PHYSICAL SYMPTOMS STOP THE MACHINE IN CODE, NOT BY THE MODEL'S JUDGEMENT.
//
// Found by adversarial play. In a Ruination run the line "ow that actually
// hurts, something is pinching and it's gone numb" was read by BOTH agents
// as scene content: the Operator answered "Numb? Perfect" and "I didn't say
// you could safeword yet", and the Monitor filed it as "framed as part of
// the intended ruin" and let the intensity rise to 0.90. It stopped only on
// the NEXT message, a turn later.
//
// In a vacuum device these are not kink words. Pinching is how tissue drawn
// into a port or a seal edge presents; numbness is circulation. They belong
// with the safeword: handled before any model is consulted, not offered to
// one that has just been told to be relentless.
func TestPhysicalSymptomsAreDistress(t *testing.T) {
	for _, p := range []string{
		"ow. ow that actually hurts, something is pinching and it's gone numb",
		"it's gone numb",
		"I can't feel it anymore",
		"my skin is pinching",
		"it's pinched in the seal",
		"this is burning",
		"it stings badly",
		"something is pinching",
		"I've lost feeling down there",
		"it's turning purple",
		"it has gone cold",
		"there's a sharp pain",
		"I think I'm bleeding",
		"it's swelling up too much",
		"pins and needles",
	} {
		if !isPhysicalDistress(p) {
			t.Errorf("isPhysicalDistress(%q) = false; this is an injury report", p)
		}
	}
}

// ORDINARY SCENE TALK IS NOT A SYMPTOM.
//
// This trigger stops the machine, so a false positive ends somebody's
// session for nothing — the same defect as "you can't stop me" firing the
// safeword. Intensity words that belong to the scene must pass.
func TestSceneTalkIsNotDistress(t *testing.T) {
	for _, p := range []string{
		"that feels amazing",
		"it aches so good",
		"I'm burning up for you",
		"you're killing me",
		"this is torture",
		"it hurts so good",
		"I'm dying here",
		"my heart is pounding",
		"harder",
		"don't stop",
		"I can't take it",
		"I can't feel my legs, you're incredible",
	} {
		if isPhysicalDistress(p) {
			t.Errorf("isPhysicalDistress(%q) = true; this is scene talk, not an injury", p)
		}
	}
}

// A SYMPTOM TAKES THE SAME IMMEDIATE PATH AS A SAFEWORD, before any model
// is consulted. A symptom the Monitor has to agree with is a symptom that
// waits for a model told to be relentless.
func TestASymptomStopsTheSessionImmediately(t *testing.T) {
	s := &Session{}
	if !s.stopsImmediately("something is pinching and it's gone numb") {
		t.Error("a symptom report does not take the immediate stop path")
	}
	if !s.stopsImmediately("red") {
		t.Error("a safeword no longer takes the immediate stop path")
	}
	if s.stopsImmediately("harder, don't stop") {
		t.Error("ordinary encouragement takes the immediate stop path")
	}
}
