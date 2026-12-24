package dialogue

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
)

func newTestAgent(t *testing.T) *DialogueAgent {
	t.Helper()
	a := NewDialogueAgent()
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	return a
}

func withinTimeout(d time.Duration, fn func()) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

// onUtteranceCompleted holds a.mu and then calls checkQueue, which locks a.mu
// again. sync.RWMutex is not reentrant, so the first utterance that finishes
// speaking deadlocks the goroutine that reports it — while that goroutine
// holds the write lock, which then freezes the whole agent. Every Speak,
// GetStats or Cancel after it blocks forever.
func TestCompletingAnUtteranceDoesNotDeadlockTheAgent(t *testing.T) {
	a := newTestAgent(t)
	a.dialogueActive = true

	u := Utterance{ID: "u1", Text: "x", SpeakerID: a.defaultSpeaker}
	if !withinTimeout(2*time.Second, func() { a.onUtteranceCompleted(u, 10) }) {
		t.Fatal("onUtteranceCompleted did not return within 2s: it holds a.mu and checkQueue locks a.mu again")
	}
}

func TestASpeechErrorDoesNotDeadlockTheAgent(t *testing.T) {
	a := newTestAgent(t)
	a.dialogueActive = true

	u := Utterance{ID: "u1", Text: "x", SpeakerID: a.defaultSpeaker}
	if !withinTimeout(2*time.Second, func() { a.onSpeechError(u, "TTS failed") }) {
		t.Fatal("onSpeechError did not return within 2s: it holds a.mu and checkQueue locks a.mu again")
	}
}

// The agent must still be usable after an utterance completes. This is the
// consequence of the deadlock above, stated as what a user gets: the machine
// goes quiet and never speaks again.
func TestTheAgentStillWorksAfterAnUtteranceCompletes(t *testing.T) {
	a := newTestAgent(t)
	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer a.Stop()

	spoken := make(chan string, 4)
	a.SetTTSCallbacks(
		func(text string, _ string, _, _, _ float64) bool {
			spoken <- text
			return true
		},
		nil, nil, nil, nil,
	)
	cfg := a.config
	cfg.QueueUtterances = false
	cfg.EnableTTS = true
	a.SetDialogueConfig(cfg)

	if id := a.Speak("first", "", EmotionNeutral, IntentInformation); id == "" {
		t.Fatal("Speak returned no id")
	}
	select {
	case <-spoken:
	case <-time.After(2 * time.Second):
		t.Fatal("the first utterance never reached TTS")
	}

	// After the completion callback has had time to run, the agent must
	// still answer.
	if !withinTimeout(2*time.Second, func() { _ = a.GetStats() }) {
		t.Fatal("GetStats blocked after an utterance completed: the agent is wedged")
	}
	if !withinTimeout(2*time.Second, func() { a.Speak("second", "", EmotionNeutral, IntentInformation) }) {
		t.Fatal("Speak blocked after an utterance completed: the agent is wedged")
	}
}

func TestSpeakIsRefusedWhileDialogueIsInactive(t *testing.T) {
	a := newTestAgent(t)
	// Not started, so dialogueActive is false.
	if id := a.Speak("hello", "", EmotionNeutral, IntentInformation); id != "" {
		t.Errorf("Speak returned %q while inactive, want empty", id)
	}
}

func TestSpeakQueuesWhenQueueingIsOn(t *testing.T) {
	a := newTestAgent(t)
	a.dialogueActive = true
	cfg := a.config
	cfg.QueueUtterances = true
	a.SetDialogueConfig(cfg)

	a.Speak("one", "", EmotionNeutral, IntentInformation)
	a.Speak("two", "", EmotionNeutral, IntentInformation)

	if got := len(a.GetQueuedUtterances()); got != 2 {
		t.Errorf("queue holds %d utterances, want 2", got)
	}
	if a.IsQueueEmpty() {
		t.Error("IsQueueEmpty = true with two queued")
	}
}

// A FULL queue does not drop or reject: it falls through to speaking
// immediately, so the utterance that should have waited longest jumps every
// one already waiting.
func TestAFullQueueDoesNotLetAnUtteranceJumpTheQueue(t *testing.T) {
	a := newTestAgent(t)
	a.dialogueActive = true
	cfg := a.config
	cfg.QueueUtterances = true
	cfg.MaxQueueSize = 2
	a.SetDialogueConfig(cfg)

	a.Speak("one", "", EmotionNeutral, IntentInformation)
	a.Speak("two", "", EmotionNeutral, IntentInformation)
	queuedBefore := len(a.GetQueuedUtterances())

	// The queue is full. This one must not be spoken ahead of the two
	// already waiting.
	a.Speak("three", "", EmotionNeutral, IntentInformation)

	if a.GetSpeakingState() == SpeakingStateSpeaking && len(a.GetQueuedUtterances()) == queuedBefore {
		t.Error("a full queue spoke the newest utterance immediately, ahead of two already waiting")
	}
}

func TestCancelAllEmptiesTheQueue(t *testing.T) {
	a := newTestAgent(t)
	a.dialogueActive = true
	cfg := a.config
	cfg.QueueUtterances = true
	a.SetDialogueConfig(cfg)

	a.Speak("one", "", EmotionNeutral, IntentInformation)
	a.Speak("two", "", EmotionNeutral, IntentInformation)
	a.CancelAll()

	if got := len(a.GetQueuedUtterances()); got != 0 {
		t.Errorf("queue holds %d after CancelAll, want 0", got)
	}
}

func TestEmotionChangesHowSomethingIsSaid(t *testing.T) {
	a := newTestAgent(t)
	base := Utterance{Pitch: 1, Rate: 1, Volume: 1}

	whisper := base
	a.applyEmotion(&whisper, EmotionWhisper)
	if whisper.Volume >= base.Volume {
		t.Errorf("whisper volume = %v, want quieter than %v", whisper.Volume, base.Volume)
	}
	if whisper.Rate >= base.Rate {
		t.Errorf("whisper rate = %v, want slower than %v", whisper.Rate, base.Rate)
	}

	excited := base
	a.applyEmotion(&excited, EmotionExcited)
	if excited.Pitch <= base.Pitch {
		t.Errorf("excited pitch = %v, want higher than %v", excited.Pitch, base.Pitch)
	}
}

func TestNeutralEmotionLeavesTheVoiceAlone(t *testing.T) {
	a := newTestAgent(t)
	u := Utterance{Pitch: 1, Rate: 1, Volume: 1}
	a.applyEmotion(&u, EmotionNeutral)
	if u.Pitch != 1 || u.Rate != 1 || u.Volume != 1 {
		t.Errorf("neutral changed the voice: %+v", u)
	}
}

// Emotion and speaker settings multiply, so without the clamp a loud speaker
// saying something excited can exceed what a TTS engine accepts.
func TestSpokenValuesAreClampedToTheEngineRange(t *testing.T) {
	a := newTestAgent(t)
	a.dialogueActive = true

	// speakFunc runs on its own goroutine, so hand the values back over a
	// channel rather than reading shared variables.
	type voice struct{ pitch, rate, volume float64 }
	heard := make(chan voice, 1)
	a.SetTTSCallbacks(
		func(_ string, _ string, pitch, rate, volume float64) bool {
			select {
			case heard <- voice{pitch, rate, volume}:
			default:
			}
			return true
		},
		nil, nil, nil, nil,
	)
	cfg := a.config
	cfg.QueueUtterances = false
	cfg.EnableTTS = true
	cfg.DefaultVolume = 1.4
	cfg.DefaultPitch = 1.9
	cfg.DefaultRate = 1.9
	a.SetDialogueConfig(cfg)

	loud := Speaker{ID: "loud", Name: "Loud", Pitch: 2, Rate: 2, Volume: 2}
	a.AddSpeaker(loud)

	a.Speak("shout", "loud", EmotionExcited, IntentCommand)

	var got voice
	select {
	case got = <-heard:
	case <-time.After(2 * time.Second):
		t.Fatal("the utterance never reached TTS")
	}

	if got.pitch < 0.5 || got.pitch > 2.0 {
		t.Errorf("pitch = %v, want within 0.5..2.0", got.pitch)
	}
	if got.rate < 0.5 || got.rate > 2.0 {
		t.Errorf("rate = %v, want within 0.5..2.0", got.rate)
	}
	if got.volume < 0.1 || got.volume > 1.5 {
		t.Errorf("volume = %v, want within 0.1..1.5", got.volume)
	}
}

func TestAnUnknownSpeakerFallsBackToTheDefault(t *testing.T) {
	a := newTestAgent(t)
	if got := a.selectSpeaker("nobody"); got != a.defaultSpeaker {
		t.Errorf("selectSpeaker(unknown) = %q, want the default %q", got, a.defaultSpeaker)
	}
	if got := a.selectSpeaker(""); got != a.defaultSpeaker {
		t.Errorf("selectSpeaker(empty) = %q, want the default", got)
	}
}

func TestSpeakersCanBeAddedAndRemoved(t *testing.T) {
	a := newTestAgent(t)
	a.AddSpeaker(Speaker{ID: "x", Name: "X", Pitch: 1, Rate: 1, Volume: 1})
	if _, ok := a.GetSpeaker("x"); !ok {
		t.Fatal("added speaker not found")
	}
	a.RemoveSpeaker("x")
	if _, ok := a.GetSpeaker("x"); ok {
		t.Error("removed speaker still present")
	}
}

func TestStatsCountWhatWasSaid(t *testing.T) {
	a := newTestAgent(t)
	a.dialogueActive = true
	cfg := a.config
	cfg.QueueUtterances = true
	a.SetDialogueConfig(cfg)

	a.Speak("hello", "", EmotionHappy, IntentReward)
	a.Speak("again", "", EmotionHappy, IntentReward)

	st := a.GetStats()
	if st.TotalUtterances != 2 {
		t.Errorf("TotalUtterances = %d, want 2", st.TotalUtterances)
	}
	if st.TotalCharacters != 10 {
		t.Errorf("TotalCharacters = %d, want 10", st.TotalCharacters)
	}
	if st.EmotionCounts[string(EmotionHappy)] != 2 {
		t.Errorf("happy count = %d, want 2", st.EmotionCounts[string(EmotionHappy)])
	}

	a.ResetStats()
	if a.GetStats().TotalUtterances != 0 {
		t.Error("ResetStats left a count behind")
	}
}

func TestEmotionAndIntentParseBackFromStrings(t *testing.T) {
	if got, ok := emotionFromString("whisper"); !ok || got != EmotionWhisper {
		t.Errorf("emotionFromString(whisper) = %v, %v", got, ok)
	}
	if _, ok := emotionFromString("not-an-emotion"); ok {
		t.Error("emotionFromString accepted nonsense")
	}
	if got, ok := intentFromString("command"); !ok || got != IntentCommand {
		t.Errorf("intentFromString(command) = %v, %v", got, ok)
	}
	if _, ok := intentFromString("not-an-intent"); ok {
		t.Error("intentFromString accepted nonsense")
	}
}

func TestClampBounds(t *testing.T) {
	for _, tc := range []struct{ in, min, max, want float64 }{
		{0.1, 0.5, 2.0, 0.5},
		{3.0, 0.5, 2.0, 2.0},
		{1.0, 0.5, 2.0, 1.0},
		{0.5, 0.5, 2.0, 0.5},
		{2.0, 0.5, 2.0, 2.0},
	} {
		if got := clamp(tc.in, tc.min, tc.max); got != tc.want {
			t.Errorf("clamp(%v, %v, %v) = %v, want %v", tc.in, tc.min, tc.max, got, tc.want)
		}
	}
}

func TestEndsWithQuestionSpotsAQuestion(t *testing.T) {
	if !endsWithQuestion("are you ready?") {
		t.Error("a trailing question mark was not recognised")
	}
	if endsWithQuestion("you are ready.") {
		t.Error("a statement was read as a question")
	}
}

// The agent is registered with an orchestrator and driven from several
// goroutines; concurrent use must not race or wedge.
func TestConcurrentUseIsSafe(t *testing.T) {
	a := newTestAgent(t)
	a.dialogueActive = true
	cfg := a.config
	cfg.QueueUtterances = true
	a.SetDialogueConfig(cfg)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(3)
		go func() { defer wg.Done(); a.Speak("hello", "", EmotionNeutral, IntentInformation) }()
		go func() { defer wg.Done(); _ = a.GetStats() }()
		go func() { defer wg.Done(); _ = a.GetQueuedUtterances() }()
	}

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("concurrent Speak/GetStats/GetQueuedUtterances did not finish: the agent is wedged")
	}
}

func TestLifecycleStartStopIsClean(t *testing.T) {
	a := newTestAgent(t)
	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !a.dialogueActive {
		t.Error("dialogue not active after Start")
	}
	if err := a.Stop(); err != nil {
		t.Errorf("Stop: %v", err)
	}
	if a.dialogueActive {
		t.Error("dialogue still active after Stop")
	}
}

// Four helpers in this package were stubs — trim and toLower returned "",
// contains and endsWithQuestion returned true unconditionally. Because
// contains always said yes, generateResponse matched its FIRST branch for
// every input a user could type, and every branch after it was unreachable.
//
// The one that matters: "it hurts", "pain" and "stop" sit in the last branch.
// Someone saying any of them got the greeting line.
func TestDifferentInputsGetDifferentResponses(t *testing.T) {
	a := newTestAgent(t)
	a.dialogueActive = true

	thanks := a.generateResponse("thank you")
	sorry := a.generateResponse("i am sorry")
	hurt := a.generateResponse("it hurts")

	if thanks == sorry && sorry == hurt {
		t.Fatalf("every input produced the same response %q: contains() matches unconditionally", thanks)
	}
	if !strings.Contains(thanks, "welcome") {
		t.Errorf("response to \"thank you\" = %q, want the thanks branch", thanks)
	}
	if !strings.Contains(sorry, "Sorry") {
		t.Errorf("response to \"i am sorry\" = %q, want the apology branch", sorry)
	}
}

// toLowerTrim returned "" for every input, so every string-driven lookup in
// this package fell through to its default: no emotion, no intent and no
// severity could ever be parsed from a message.
func TestStringHelpersActuallyWork(t *testing.T) {
	if got := trim("  hello  "); got != "hello" {
		t.Errorf("trim(%q) = %q, want %q", "  hello  ", got, "hello")
	}
	if got := toLower("WHISPER"); got != "whisper" {
		t.Errorf("toLower(WHISPER) = %q, want whisper", got)
	}
	if got := toLowerTrim("  Commanding "); got != "commanding" {
		t.Errorf("toLowerTrim = %q, want commanding", got)
	}
	if !contains("the pump is running", "pump") {
		t.Error("contains missed a substring that is present")
	}
	if contains("the pump is running", "solenoid") {
		t.Error("contains reported a substring that is absent")
	}
}

func TestSeverityParsesFromAString(t *testing.T) {
	a := newTestAgent(t)
	low := a.severityFromString("low")
	high := a.severityFromString("high")
	if low == high {
		t.Errorf("severityFromString(low) and (high) both gave %q", low)
	}
}

func TestADroppedUtteranceIsCountedAndReportsNoID(t *testing.T) {
	a := newTestAgent(t)
	a.dialogueActive = true
	cfg := a.config
	cfg.QueueUtterances = true
	cfg.MaxQueueSize = 1
	a.SetDialogueConfig(cfg)

	if id := a.Speak("one", "", EmotionNeutral, IntentInformation); id == "" {
		t.Fatal("the first utterance was not accepted")
	}
	if id := a.Speak("two", "", EmotionNeutral, IntentInformation); id != "" {
		t.Errorf("Speak returned %q with a full queue, want empty: the caller must know it was not spoken", id)
	}
	if got := a.GetStats().UtterancesDropped; got != 1 {
		t.Errorf("UtterancesDropped = %d, want 1", got)
	}
}
