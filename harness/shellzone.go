package harness

import (
	"fmt"
	"time"
)

// shellZoneOf reads the zone a stimulation action names.
//
// Empty means the insert, which is what every action written before zones
// existed carries — see ZoneFor. The error is returned rather than swallowed
// because a model that named the tank asked for the wrong thing, and an
// error it reads next turn teaches it that while a silent remap teaches it
// the request worked.
func shellZoneOf(a Action) (Zone, error) {
	return ZoneFor(str(a.Params, "zone"))
}

// execShell drives the outer shell, and it is deliberately NOT the path the
// insert takes.
//
// THE SENSATION CAP AND THE RAMP LIMITER DO NOT APPLY HERE, and that is the
// whole point of the branch. Session.cap answers "how hard should this
// feel": the game's ceiling, the plan's, the user's own words, the silent
// default. The shell answers something else entirely — whether the cup stays
// on a body. Run the grip through the sensation cap and a user asking for
// gentler gets a weaker hold, which is backwards; run it through the ramp
// and the grip cannot grab quickly or recover after a slip.
//
// The shell is still bounded, by its own band: ClampShellPressure, 10-50,
// with the floor live only while the insert is engaged so that a cup
// someone is taking off is not re-gripped.
//
// Duty is NOT recorded for the shell. The duty tracker measures how long a
// body has been under stimulation; grip is not stimulation, and feeding it
// in would have the cup's own hold count against her time under the cup.
// Whether a long grip needs a limit of its own is a bench question.
func (s *Session) execShell(a Action) Result {
	want := IntensityToMmHg(num(a.Params, "level"))

	s.mu.Lock()
	engaged := s.insertLevel > 0
	s.mu.Unlock()

	got, note := ClampShellPressure(want, engaged)

	p := make(map[string]any, len(a.Params)+1)
	for k, v := range a.Params {
		p[k] = v
	}
	p["mmHg"] = got
	// The level is left as the Operator sent it; mmHg is what was done.
	a.Params = p

	res := s.exec.Execute(a)
	if note != "" {
		res.Detail = res.Detail + " — " + note
	}
	return res
}

// sampleInsert records where the insert is, for the two things that need to
// know: the shell's floor, and the vent gate.
//
// VentGate.Sample had NO production caller. A gate nothing feeds reports
// that the insert has never read zero, so it would refuse every shell vent
// forever — or, had it defaulted the other way, permit one while a body was
// still hooked onto the 4 mm undercut.
func (s *Session) sampleInsert(level float64) {
	mmHg := IntensityToMmHg(level)
	s.mu.Lock()
	s.insertLevel = level
	if s.ventGate == nil {
		s.ventGate = NewVentGate()
	}
	g := s.ventGate
	s.mu.Unlock()
	g.Sample(time.Now(), mmHg)
}

// shellDryRunLine names the chamber. A shell command that logged as a plain
// intensity was indistinguishable from an insert one in the transcript,
// which is how four fabricated "shell locked at 35 mmHg" lines went by
// without anything contradicting them.
func shellDryRunLine(a Action) string {
	return fmt.Sprintf("[dry-run] shell -> %.1f mmHg", num(a.Params, "mmHg"))
}
