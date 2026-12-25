package harness

import "time"

// How a session ended. A history that files every ending as "finished"
// cannot answer the one question worth asking afterwards: which nights did
// I tap out of, and at what level.
const (
	EndSafeword   = "safeword"    // the user said a stop word
	EndStopButton = "stop button" // the console's STOP
	EndFinished   = "finished"    // the arc ran to its end
	EndFault      = "fault"       // something stopped it that was not a person

	// EndDistress: the user reported their body being harmed — numbness,
	// pinching, a colour change — and the machine stopped itself.
	//
	// Its own reason, and not EndSafeword, because the person did not
	// CHOOSE to stop: the machine stopped because it was hurting them.
	// Folding the two together would hide how often that happens behind a
	// count of ordinary tap-outs, and that number is the single most
	// important thing this history can tell anybody.
	EndDistress = "distress"

	// EndGripFailure: the anti-detachment backstop fired. The shell's seal
	// was failing while the insert was still engaged.
	//
	// Its own reason, and not EndFault, for the same arithmetic reason
	// EndDistress is not EndSafeword. A grip failure is the one fault that
	// means the cup was coming off a body with a 4 mm insert undercut
	// hooked into it, and counting it among ordinary faults would hide how
	// often the seal actually fails behind ADC timeouts and model errors.
	EndGripFailure = "grip failure"

	// EndLost: the game reached its own lose condition.
	//
	// Separate from EndFinished, and that separation is a correction to an
	// earlier fix of mine tonight. Filing any resolved game as "finished"
	// stopped wins being called faults, and in the same stroke made every
	// LOSS read as a clean finish — a denial run that ended in an orgasm
	// rendered green, identical to a perfect night.
	EndLost = "lost"
)

// EndReason is how this session ended, or "" while it is still running.
func (s *Session) EndReason() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.done {
		return ""
	}
	return s.endReason
}

// EndWord is the word that ended it, when a safeword did. Empty otherwise.
//
// Worth keeping separate from the reason: "pineapple" and "red" are both
// safewords, but which one came out says something about how deliberate the
// stop was — a chosen word is remembered, a built-in is reached for.
func (s *Session) EndWord() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.endWord
}

// Duration is how long the session lasted. A safeword at four minutes and
// one at forty are different nights.
func (s *Session) Duration() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := s.createdAt
	if !s.startedAt.IsZero() {
		start = s.startedAt
	}
	if start.IsZero() {
		return 0
	}
	end := time.Now()
	if !s.endedAt.IsZero() {
		end = s.endedAt
	}
	return end.Sub(start)
}

// noteEndLocked records how a session ended. First writer wins: a session
// ends once, and a later path seeing done must not relabel why.
func (s *Session) noteEndLocked(reason, word string) {
	if s.endReason != "" {
		return
	}
	s.endReason = reason
	s.endWord = word
	s.endedAt = time.Now()
}

// stopWordIn returns which stop word appears in the text: the chosen one if
// it is there, otherwise whichever built-in is. Used for the record only —
// the decision to stop was already made.
func stopWordIn(text, chosen string) string {
	words := safewordFields(text)
	if chosen != "" {
		for _, w := range words {
			if w == chosen {
				return w
			}
		}
	}
	for _, w := range words {
		if isBuiltinStopWord(w) {
			return w
		}
	}
	return ""
}

// EndDetail is why a safety stop fired, in the Monitor's own words.
func (s *Session) EndDetail() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.endDetail
}

// endedByMonitor records a stop the safety layer made, not a person.
//
// A Monitor halting a session because the continuous-draw limit was reached
// is the most interesting ending to be able to look back on, and it was
// filed under the same word as an arc that simply ran out. They are not the
// same event: one is the machine protecting you, the other is a plan
// finishing.
func (s *Session) endedByMonitor(detail string) {
	s.mu.Lock()
	s.endDetail = detail
	s.noteEndLocked(EndFault, "")
	s.done = true
	s.mu.Unlock()
}
