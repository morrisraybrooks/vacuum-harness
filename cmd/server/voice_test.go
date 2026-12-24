package main

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type recordedRun struct {
	mu   sync.Mutex
	runs [][]string
	err  error
	hold time.Duration
}

func (r *recordedRun) run(args []string) error {
	r.mu.Lock()
	r.runs = append(r.runs, append([]string{}, args...))
	hold, err := r.hold, r.err
	r.mu.Unlock()
	if hold > 0 {
		time.Sleep(hold)
	}
	return err
}

func (r *recordedRun) last() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.runs) == 0 {
		return nil
	}
	return r.runs[len(r.runs)-1]
}

func (r *recordedRun) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.runs)
}

func flagValue(args []string, flag string) (string, bool) {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1], true
		}
	}
	return "", false
}

// Speaking must block until the words are actually out. The dialogue agent
// times speakFunc and reports that as the utterance duration, and paces its
// queue on it, so returning early would make every line overlap the next.
func TestSpeakingWaitsForTheWordsToFinish(t *testing.T) {
	rec := &recordedRun{hold: 150 * time.Millisecond}
	v := newVoice(rec.run)

	start := time.Now()
	if !v.speak("hello there", "neutral", 1.0, 1.0, 1.0) {
		t.Fatal("speak reported failure")
	}
	if elapsed := time.Since(start); elapsed < 140*time.Millisecond {
		t.Errorf("speak returned after %s, before the speech finished", elapsed)
	}

	if args := rec.last(); !containsArg(args, "-w") {
		t.Errorf("spd-say was not asked to wait: %v", args)
	}
}

func containsArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

// The text goes as one argument, never through a shell. An utterance is
// generated text and could contain anything.
func TestTheTextIsPassedAsASingleArgument(t *testing.T) {
	rec := &recordedRun{}
	v := newVoice(rec.run)

	nasty := `good; rm -rf / && echo "$(whoami)"`
	v.speak(nasty, "neutral", 1.0, 1.0, 1.0)

	args := rec.last()
	if args[len(args)-1] != nasty {
		t.Errorf("the text was not the final single argument: %v", args)
	}
	for _, a := range args[:len(args)-1] {
		if strings.Contains(a, "rm -rf") {
			t.Errorf("the text leaked into another argument: %q", a)
		}
	}
}

// The agent speaks in 0.5..2.0 for pitch and rate and 0.1..1.5 for volume,
// centred on 1.0. spd-say takes -100..100, centred on 0.
func TestVoiceValuesMapOntoTheEngineScale(t *testing.T) {
	cases := []struct {
		pitch, rate, volume          float64
		wantPitch, wantRate, wantVol string
	}{
		{1.0, 1.0, 1.0, "0", "0", "0"},
		{2.0, 2.0, 1.5, "100", "100", "100"},
		{0.5, 0.5, 0.1, "-100", "-100", "-100"},
	}
	for _, c := range cases {
		rec := &recordedRun{}
		v := newVoice(rec.run)
		v.speak("x", "neutral", c.pitch, c.rate, c.volume)
		args := rec.last()

		if got, _ := flagValue(args, "-p"); got != c.wantPitch {
			t.Errorf("pitch %.2f -> %q, want %q", c.pitch, got, c.wantPitch)
		}
		if got, _ := flagValue(args, "-r"); got != c.wantRate {
			t.Errorf("rate %.2f -> %q, want %q", c.rate, got, c.wantRate)
		}
		if got, _ := flagValue(args, "-i"); got != c.wantVol {
			t.Errorf("volume %.2f -> %q, want %q", c.volume, got, c.wantVol)
		}
	}
}

// Nothing may leave the engine's range, whatever it is handed.
func TestEngineValuesAreNeverOutOfRange(t *testing.T) {
	rec := &recordedRun{}
	v := newVoice(rec.run)
	v.speak("x", "neutral", 99, -99, 1000)

	args := rec.last()
	for _, f := range []string{"-p", "-r", "-i"} {
		got, _ := flagValue(args, f)
		n, err := strconv.Atoi(got)
		if err != nil || n > 100 || n < -100 {
			t.Errorf("%s = %q, outside -100..100", f, got)
		}
	}
}

// The agent's voice names are characters, not engine voices. An unmapped one
// must not be handed to spd-say as if it were.
func TestAnUnknownVoiceIsNotPassedToTheEngine(t *testing.T) {
	rec := &recordedRun{}
	v := newVoice(rec.run)
	v.speak("x", "not_a_real_voice", 1, 1, 1)

	if got, ok := flagValue(rec.last(), "-y"); ok && got == "not_a_real_voice" {
		t.Errorf("an unmapped character name was passed as an engine voice: %q", got)
	}
}

// A failed command is reported as failure, so the agent raises a speech error
// instead of recording an utterance that was never heard.
func TestAFailedCommandIsReportedAsFailure(t *testing.T) {
	rec := &recordedRun{err: errors.New("no speech daemon")}
	v := newVoice(rec.run)

	if v.speak("hello", "neutral", 1, 1, 1) {
		t.Error("a failed spd-say was reported as a successful utterance")
	}
}

// Stop cancels what is being said.
func TestStopCancelsSpeech(t *testing.T) {
	rec := &recordedRun{}
	v := newVoice(rec.run)
	if !v.stop() {
		t.Fatal("stop reported failure")
	}
	if !containsArg(rec.last(), "-C") {
		t.Errorf("stop did not cancel: %v", rec.last())
	}
}

// isSpeaking is true while it is talking and false once it is done.
func TestIsSpeakingTracksTheUtterance(t *testing.T) {
	rec := &recordedRun{hold: 200 * time.Millisecond}
	v := newVoice(rec.run)

	if v.isSpeaking() {
		t.Error("it claimed to be speaking before anything was said")
	}
	done := make(chan struct{})
	go func() { defer close(done); v.speak("a longer line", "neutral", 1, 1, 1) }()

	time.Sleep(60 * time.Millisecond)
	if !v.isSpeaking() {
		t.Error("it did not report speaking while mid-utterance")
	}
	<-done
	if v.isSpeaking() {
		t.Error("it still reported speaking after finishing")
	}
	if rec.count() == 0 {
		t.Error("nothing was run")
	}
}
