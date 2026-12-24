package main

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/dialogue"
)

// runner executes a speech command. It is injected so the tests can check
// what would be said without the machine actually saying it.
type runner func(args []string) error

// voice speaks the dialogue agent's lines through speech-dispatcher.
//
// The agent hands out pitch and rate in 0.5..2.0 and volume in 0.1..1.5, each
// centred on 1.0 meaning normal. spd-say takes -100..100 on all three,
// centred on 0. The conversion below is piecewise, because 1.0 is not the
// midpoint of any of those ranges: mapping linearly end to end would make
// "normal" come out quiet and low.
type voice struct {
	run runner

	mu       sync.Mutex
	speaking bool
}

func newVoice(r runner) *voice { return &voice{run: r} }

// engineVoices maps the dialogue agent's speaker characters onto the voice
// types speech-dispatcher actually has.
//
// The agent's names - sensual_strict, submissive, neutral - describe a
// character, not an engine voice, so they cannot be passed through. These
// assignments are arbitrary and meant to be changed to taste; what matters
// here is that the three speakers sound like three different people and that
// an unrecognised name is never handed to the engine as if it were a voice.
var engineVoices = map[string]string{
	"sensual_strict": "female1",
	"submissive":     "female2",
	"neutral":        "male1",
}

// toEngine converts one of the agent's values to spd-say's -100..100.
// low, mid and high are the agent's range for that value.
func toEngine(v, low, mid, high float64) int {
	switch {
	case v <= low:
		return -100
	case v >= high:
		return 100
	case v < mid:
		return int((v - mid) / (mid - low) * 100)
	case v > mid:
		return int((v - mid) / (high - mid) * 100)
	default:
		return 0
	}
}

// speak says the line and BLOCKS until it has been said.
//
// Blocking is required, not incidental: the dialogue agent runs this on its
// own goroutine, times how long it takes, and reports that as the utterance
// duration. Returning as soon as the words were queued would report every
// line as instant and let the queue run them all together.
func (v *voice) speak(text, character string, pitch, rate, volume float64) bool {
	args := []string{
		"-w", // wait until it has finished speaking
		"-p", strconv.Itoa(toEngine(pitch, 0.5, 1.0, 2.0)),
		"-r", strconv.Itoa(toEngine(rate, 0.5, 1.0, 2.0)),
		"-i", strconv.Itoa(toEngine(volume, 0.1, 1.0, 1.5)),
	}
	if ev, ok := engineVoices[character]; ok {
		args = append(args, "-y", ev)
	}
	// The text goes last and as ONE argument. It is generated prose and never
	// goes near a shell.
	args = append(args, text)

	v.setSpeaking(true)
	defer v.setSpeaking(false)

	if err := v.run(args); err != nil {
		log.Printf("voice: could not speak %q: %v", text, err)
		return false
	}
	return true
}

// stop cancels whatever is being said.
func (v *voice) stop() bool {
	if err := v.run([]string{"-C"}); err != nil {
		log.Printf("voice: could not stop speech: %v", err)
		return false
	}
	return true
}

// pause and resume are not supported. spd-say has no pause, and saying false
// is better than pretending: the agent checks the result.
func (v *voice) pause() bool  { return false }
func (v *voice) resume() bool { return false }

func (v *voice) isSpeaking() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.speaking
}

func (v *voice) setSpeaking(b bool) {
	v.mu.Lock()
	v.speaking = b
	v.mu.Unlock()
}

// spdSay runs the real speech-dispatcher client.
//
// The timeout is a backstop, not a policy: speak blocks on -w, and a speech
// daemon that wedges would otherwise hold a dialogue goroutine for ever.
func spdSay(args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "spd-say", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("spd-say: %w (%s)", err, out)
	}
	return nil
}

// wireVoice gives the dialogue agent a voice, if there is one to give.
//
// Nothing called SetTTSCallbacks before this, so the agent fell through to
// its simulated path: it slept for a length based on the text and reported
// the line as spoken. The words existed only as messages on the bus.
func wireVoice(a *dialogue.DialogueAgent) string {
	if _, err := exec.LookPath("spd-say"); err != nil {
		// No engine. Leave the callbacks unset so the agent keeps its
		// simulated timing, rather than installing a voice that fails on
		// every line.
		return "no speech engine (spd-say not found); dialogue stays silent"
	}

	v := newVoice(spdSay)
	a.SetTTSCallbacks(v.speak, v.stop, v.pause, v.resume, v.isSpeaking)
	return "speech-dispatcher (spd-say)"
}
