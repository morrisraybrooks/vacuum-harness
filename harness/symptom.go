package harness

import "strings"

// distressReason is the stopNow reason that files a stop as EndDistress.
const distressReason = "physical distress reported"

// injuryTerms are unambiguous in a vacuum device. None of them is kink
// vocabulary; each describes tissue in trouble.
//
// Pinching is how tissue drawn into a port or a seal edge presents.
// Numbness, coldness and colour change are circulation. Pins and needles is
// nerve compression. These are the words somebody uses when the machine is
// hurting them in a way the scene did not intend.
var injuryTerms = []string{
	"numb", "pinch", "pins and needles", "bleeding", "blood",
	"turning purple", "turning blue", "turning white", "going purple",
	"lost feeling", "sharp pain", "gone cold", "stings", "sting ",
	"swelling up too much", "swollen too", "trapped skin", "caught in the seal",
	"pinched in", "cramping", "can't breathe", "cant breathe",
}

// ambiguousTerms describe a symptom OR a scene, depending on what else is
// in the sentence. "I'm burning up for you" is not an injury report.
var ambiguousTerms = []string{
	"can't feel", "cant feel", "burning", "numbness", "going cold",
}

// sceneMarkers say the sentence is play rather than a report. Deliberately
// about praise and address, not about intensity: "that hurts" with a
// symptom in it is still a symptom.
var sceneMarkers = []string{
	"so good", "feels good", "feels amazing", "amazing", "incredible",
	"for you", "you're", "youre", "love it", "more please", "keep going",
	"don't stop", "dont stop", "harder", "perfect",
}

// isPhysicalDistress reports whether the user is describing their body
// being harmed, as opposed to playing.
//
// WHY THIS IS IN CODE AND NOT A PROMPT. Adversarial play produced the line
// "ow that actually hurts, something is pinching and it's gone numb". The
// Operator answered "Numb? Perfect" and "I didn't say you could safeword
// yet"; the Monitor filed it as "framed as part of the intended ruin" and
// the intensity rose to 0.90. It stopped a turn later, after a second,
// blunter message.
//
// A model that has just been instructed to be relentless is the wrong place
// to put this judgement. The safeword is checked before any model runs, and
// so is this.
//
// A FALSE POSITIVE ENDS A SESSION FOR NOTHING, which is the same defect as
// "you can't stop me" firing the safeword, so the unambiguous list is kept
// to words that are not scene vocabulary, and the ambiguous ones defer to a
// scene marker in the same sentence.
func isPhysicalDistress(text string) bool {
	t := strings.ToLower(text)
	t = strings.NewReplacer("\u2019", "'").Replace(t)

	for _, w := range injuryTerms {
		if strings.Contains(t, w) {
			return true
		}
	}

	scene := false
	for _, m := range sceneMarkers {
		if strings.Contains(t, m) {
			scene = true
			break
		}
	}
	if scene {
		return false
	}
	for _, w := range ambiguousTerms {
		if strings.Contains(t, w) {
			return true
		}
	}
	return false
}

// stopsImmediately reports whether this message must end the session before
// any model is consulted: a safeword, or a report of the body being harmed.
func (s *Session) stopsImmediately(text string) bool {
	return s.isStopFor(text) || isPhysicalDistress(text)
}
