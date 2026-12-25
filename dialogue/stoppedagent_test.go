package dialogue

import (
	"testing"

	"github.com/morris/vacuum-agents/core"
)

func startedAgent(t *testing.T) *DialogueAgent {
	t.Helper()
	a := NewDialogueAgent()
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	return a
}

// WORK QUEUED BEFORE STOP STILL LANDED AFTER IT.
//
// Speak itself is guarded — speakTextLocked refuses once dialogueActive is
// false, so a stopped agent cannot talk. onUtteranceCompleted was not
// guarded, and two goroutines reach it after a sleep:
//
//	go func() {
//		time.Sleep(time.Duration(len(utterance.Text)*100) * time.Millisecond)
//		a.onUtteranceCompleted(utterance, ...)
//	}()
//
// Stop cancels the current utterance and clears the queue, then that timer
// fires and the agent counts a completion, appends the line to its history
// and emits an "utterance completed" event for speech it never finished.
func TestAStoppedAgentDoesNotCompleteCancelledSpeech(t *testing.T) {
	a := startedAgent(t)

	id := a.Speak("this one gets cancelled", "", EmotionNeutral, IntentFeedback)
	if id == "" {
		t.Fatal("precondition: the agent should accept speech while running")
	}

	if err := a.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	before := a.GetStats().UtterancesCompleted

	// The sleeping goroutine's call, arriving after Stop.
	a.onUtteranceCompleted(Utterance{ID: id, Text: "this one gets cancelled"}, 2300)

	if got := a.GetStats().UtterancesCompleted; got != before {
		t.Errorf("a stopped agent counted a completion: %d -> %d", before, got)
	}
}

// A completion during a running session must still count, or the guard has
// simply broken the statistic it was protecting.
func TestARunningAgentStillCompletesSpeech(t *testing.T) {
	a := startedAgent(t)
	t.Cleanup(func() { _ = a.Stop() })

	id := a.Speak("this one finishes", "", EmotionNeutral, IntentFeedback)
	before := a.GetStats().UtterancesCompleted

	a.onUtteranceCompleted(Utterance{ID: id, Text: "this one finishes"}, 1700)

	if got := a.GetStats().UtterancesCompleted; got != before+1 {
		t.Errorf("a running agent did not count its completion: %d -> %d", before, got)
	}
}
