package core

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// MESSAGE TYPES WIRED AT ONE END ONLY.
//
// This is the defect shape that produced most of today's findings: a
// handler with no publisher, or a publisher with no handler, where nothing
// errors and nothing logs — the message simply never arrives, or never
// leaves. MessageConsequenceRequest was sent to "consequence_director" at
// PriorityHigh and dropped on the floor for exactly this reason.
//
// These two lists are the known state. The test fails when a type joins
// them or leaves them, so the next one is a decision rather than a
// discovery.

// listenedButNeverSent have a handler in production and no publisher. They
// are inbound API: something outside could send one, nothing inside does.
var listenedButNeverSent = map[string]string{
	"MessageCreateGame":    "bus route into GameDirector.CreateGame; the HTTP API calls the method directly",
	"MessageStartGame":     "bus route into GameDirector.StartGame; same",
	"MessageEndGame":       "bus route into GameDirector.EndGame; same",
	"MessageDialogueSpeak": "bus route into DialogueAgent.Speak; nothing asks it to speak over the bus",
	"MessageSafetyVeto":    "bus route into SafetyGuardianAgent.VetAction, which IS called directly from cmd/server's consequence path",
	"MessageMotionData":    "MotionJudge's only live input; nothing publishes motion data because no accelerometer is fitted",
}

// sentButNeverListened are published and nothing subscribes. Each one is a
// fact that leaves the system and is never read.
var sentButNeverListened = map[string]string{
	"MessageCalibrationComplete": "MotionJudge announces calibration; nobody waits for it",
	"MessageGameCreated":         "GameDirector announces creation; consumers use MessageGameStarted",
	"MessageUserSpeech":          "DialogueAgent announces what it heard; nothing acts on the transcript",
}

// declaredButUnused are message types that exist as constants and are
// neither published nor handled anywhere. These are dead vocabulary rather
// than broken wiring: nothing is silently dropped, because nothing is sent.
// They are the names someone expected the system to need.
//
// MessageConsequenceRequest joined this list when its only publisher was
// removed: MotionJudge sent it to a director that had no handler for it,
// alongside a MessageMotionViolation that the director DOES handle, so
// wiring it up would have punished every violation twice.
var declaredButUnused = map[string]string{
	"MessageConsequenceRequest":  "was MotionJudge's duplicate punishment request; sender removed",
	"MessageRewardRequest":       "consequences are triggered by category, not requested by message",
	"MessagePunishmentRequest":   "same",
	"MessageFluidData":           "the fluid analyst has no sensors to report from",
	"MessageEjaculationDetected": "same; it emits MessageOrgasmDetected instead",
	"MessageLeakageDetected":     "same",
	"MessageSystemWarning":       "the monitor logs and changes state rather than broadcasting",
	"MessageSystemError":         "same",
	"MessageSystemCritical":      "same",
	"MessageCalibrationStart":    "calibration is started by a direct call",
	"MessageAgentHeartbeat":      "liveness is MessagePing/MessagePong",
	"MessageAgentError":          "agents log errors; nothing collects them over the bus",
}

func productionGoFiles(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	root := ".."
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if strings.Contains(p, "/.git") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[p] = string(b)
		return nil
	})
	if err != nil {
		t.Fatalf("walking the repo: %v", err)
	}
	if len(out) < 20 {
		t.Fatalf("only found %d production files; the walk is wrong", len(out))
	}
	return out
}

func countEnds(t *testing.T, name string) (listeners, senders int) {
	t.Helper()
	files := productionGoFiles(t)
	listen := regexp.MustCompile(`(OnMessage|Subscribe)\([^)]*\bcore\.` + name + `\b|(OnMessage|Subscribe)\([^)]*\b` + name + `\b`)
	send := regexp.MustCompile(`NewAgentMessage\(\s*(core\.)?` + name + `\b`)
	for p, src := range files {
		// A type's own declaration in core/types.go is neither end.
		if strings.HasSuffix(p, "core/types.go") {
			continue
		}
		listeners += len(listen.FindAllString(src, -1))
		senders += len(send.FindAllString(src, -1))
	}
	return listeners, senders
}

// Every type on the listened-but-never-sent list still has no publisher. If
// one gains a publisher, take it off the list: the route is live now.
func TestTheUnsentMessagesAreStillUnsent(t *testing.T) {
	for name, why := range listenedButNeverSent {
		listeners, senders := countEnds(t, name)
		if senders > 0 {
			t.Errorf("%s is listed as never sent but has %d publisher(s) now — take it off the list (%s)",
				name, senders, why)
		}
		if listeners == 0 {
			t.Errorf("%s is listed as having a handler and now has none — take it off the list (%s)",
				name, why)
		}
	}
}

// And every type on the sent-but-never-listened list still has no handler.
func TestTheUnreadMessagesAreStillUnread(t *testing.T) {
	for name, why := range sentButNeverListened {
		listeners, senders := countEnds(t, name)
		if listeners > 0 {
			t.Errorf("%s is listed as never read but has %d handler(s) now — take it off the list (%s)",
				name, listeners, why)
		}
		if senders == 0 {
			t.Errorf("%s is listed as being published and now is not — take it off the list (%s)",
				name, why)
		}
	}
}

// THE RATCHET: every message type declared in core is either wired at both
// ends or named on one of the two lists above. A new type that nobody
// connects fails here rather than being found months later.
func TestEveryMessageTypeIsWiredOrAccountedFor(t *testing.T) {
	src, err := os.ReadFile("types.go")
	if err != nil {
		t.Fatalf("reading types.go: %v", err)
	}
	decl := regexp.MustCompile(`(?m)^\s*(Message[A-Za-z0-9_]+)\s+MessageType\s*=`)
	matches := decl.FindAllStringSubmatch(string(src), -1)
	if len(matches) < 10 {
		t.Fatalf("found only %d message types in types.go; the pattern is wrong", len(matches))
	}

	for _, m := range matches {
		name := m[1]
		if _, ok := listenedButNeverSent[name]; ok {
			continue
		}
		if _, ok := sentButNeverListened[name]; ok {
			continue
		}
		if _, ok := declaredButUnused[name]; ok {
			continue
		}
		listeners, senders := countEnds(t, name)
		if listeners == 0 && senders == 0 {
			t.Errorf("%s is declared and neither sent nor handled anywhere, and is on neither list", name)
			continue
		}
		if listeners == 0 {
			t.Errorf("%s is published by %d place(s) and handled by nothing, and is on neither list",
				name, senders)
		}
		if senders == 0 {
			t.Errorf("%s is handled by %d place(s) and published by nothing, and is on neither list",
				name, listeners)
		}
	}
}

// And the dead vocabulary is still dead. A type that gains an end has
// become real wiring and belongs on one of the other lists, or on neither.
func TestTheUnusedMessageTypesAreStillUnused(t *testing.T) {
	for name, why := range declaredButUnused {
		listeners, senders := countEnds(t, name)
		if listeners > 0 || senders > 0 {
			t.Errorf("%s is listed as unused but now has %d handler(s) and %d publisher(s) — take it off the list (%s)",
				name, listeners, senders, why)
		}
	}
}
