package harness

import (
	"strings"
	"testing"
)

// The exact reply that leaked in the live two-orgasm run. The model copied
// the prompt's own schema style into its values — "phase" got the whole
// pipe-separated enum and "target_intensity" got the literal range
// "0.0-1.00", which is not a number — so the JSON is malformed.
const leakedPlannerReply = `{"say":"Good girl, two orgasms coming your way—let's plot the fastest route to that finish line. You good with that?", "plan":{"phase":"warmup|tease|build|edge|climax|cooldown","target_intensity":0.0-1.00,"approx_seconds":30-600,"mood":"sharp, teasing, in control","note":"give her a taste first","limit_intensity":0.0},"ready":false}`

// THE PLANNER SHOWED THE USER RAW JSON AS THE MACHINE'S SPEECH.
//
//	var pt PlanTalk
//	if obj := extractJSONObject(raw); obj != "" {
//		_ = json.Unmarshal([]byte(obj), &pt)   // error discarded
//	}
//	if strings.TrimSpace(pt.Say) == "" {
//		pt.Say = strings.TrimSpace(raw)        // the ENTIRE blob
//	}
//
// Four of five turns in the live run came back like this. The Operator path
// has salvageSay for exactly this case and pulls out just the sentence; the
// planner never called it.
func TestAMalformedPlanDoesNotLeakJSONToTheUser(t *testing.T) {
	say := planSay(leakedPlannerReply)

	for _, forbidden := range []string{`{"say"`, `"plan"`, `target_intensity`, `limit_intensity`, `"ready"`} {
		if strings.Contains(say, forbidden) {
			t.Errorf("the machine's line contains raw JSON (%q):\n%s", forbidden, say)
		}
	}
	if !strings.Contains(say, "two orgasms coming your way") {
		t.Errorf("the actual sentence was lost: %q", say)
	}
}

// Well-formed JSON must still be read normally.
func TestAWellFormedPlanIsReadNormally(t *testing.T) {
	raw := `{"say":"Hands down. We start slow.","plan":{"phase":"warmup","target_intensity":0.3,"mood":"calm","note":"ease in"},"ready":true}`

	if got := planSay(raw); got != "Hands down. We start slow." {
		t.Errorf("planSay(well-formed) = %q", got)
	}
}

// And a reply with no JSON at all is plain speech, not an error.
func TestPlainProseIsStillSpoken(t *testing.T) {
	if got := planSay("Tell me how hard you want it."); got != "Tell me how hard you want it." {
		t.Errorf("planSay(prose) = %q", got)
	}
}

// Nothing usable at all must not produce an empty turn.
func TestAnUnusableReplyStillSaysSomething(t *testing.T) {
	if got := planSay(`{"plan":{"phase":"warmup"}}`); strings.TrimSpace(got) == "" {
		t.Error("an unusable reply produced an empty line")
	}
}
