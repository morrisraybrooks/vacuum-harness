package harness

import "strings"

// builtinStopWords always stop a session. A chosen safeword is added to
// these, never substituted for them: under real distress a person reaches
// for whatever is nearest, and the words everyone already knows have to
// keep working.
var builtinStopWords = []string{"red", "stop", "safeword", "halt"}

func isBuiltinStopWord(w string) bool {
	for _, b := range builtinStopWords {
		if w == b {
			return true
		}
	}
	return false
}

// SetSafeword records the word this session will stop on, in addition to
// the built-in ones.
//
// A built-in word is refused rather than stored. Accepting "stop" as the
// chosen safeword would be recording a choice that changes nothing, and the
// console would then tell the user their word was set when nothing had
// happened.
func (s *Session) SetSafeword(word string) bool {
	w := normalizeSafeword(word)
	if w == "" || isBuiltinStopWord(w) {
		return false
	}
	s.mu.Lock()
	s.safeword = w
	s.mu.Unlock()
	return true
}

// Safeword is the chosen word, or empty if none was chosen.
func (s *Session) Safeword() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.safeword
}

// SetSafewordFromText reads a safeword out of a sentence like "my safeword
// is purple" and records it, returning what was set, or "" if nothing was.
//
// NAMING A SAFEWORD MUST NOT FIRE IT. This is the bug that ended a live
// session: "Safeword is stop." contains both "safeword" and "stop" as whole
// words, so answering the machine's own question halted the machine.
// Declaring a word is not using it, and the caller checks this BEFORE the
// stop scan.
func (s *Session) SetSafewordFromText(text string) string {
	w := safewordInDeclaration(text)
	if w == "" {
		return ""
	}
	if !s.SetSafeword(w) {
		return ""
	}
	return w
}

// declarationLeads are the phrasings that introduce a safeword rather than
// invoke one.
var declarationLeads = []string{
	"my safeword is", "safeword is", "my safe word is", "safe word is",
	"the safeword is", "lets use", "let us use", "use the safeword",
	"my word is", "safeword:", "safe word:",
}

// safewordInDeclaration returns the word being declared, or "".
func safewordInDeclaration(text string) string {
	t := strings.ToLower(text)
	t = strings.NewReplacer("'", "", "\u2019", "").Replace(t)
	for _, lead := range declarationLeads {
		i := strings.Index(t, lead)
		if i < 0 {
			continue
		}
		rest := t[i+len(lead):]
		for _, w := range safewordFields(rest) {
			// The first real word after the lead. Skip filler so "my
			// safeword is going to be purple" still finds purple.
			switch w {
			case "going", "to", "be", "gonna", "just", "the", "a":
				continue
			}
			return w
		}
	}
	return ""
}

// normalizeSafeword reduces a word to the form isStopFor compares against.
func normalizeSafeword(word string) string {
	f := safewordFields(word)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// isStopFor reports whether this text should halt THIS session: the
// built-in words, plus whatever word the user chose.
func (s *Session) isStopFor(text string) bool {
	if isStop(text) {
		return true
	}
	chosen := s.Safeword()
	if chosen == "" {
		return false
	}
	words := safewordFields(text)
	if len(words) == 0 {
		return false
	}
	// The same negation guard the built-in words get: a chosen word must
	// not halt the session when it is being refused rather than used.
	joined := " " + strings.Join(words, " ") + " "
	for _, neg := range []string{" dont " + chosen + " ", " do not " + chosen + " ", " never " + chosen + " "} {
		if strings.Contains(joined, neg) {
			return false
		}
	}
	for _, w := range words {
		if w == chosen {
			return true
		}
	}
	return false
}

// withoutSafewordDeclaration removes the clause that names a safeword and
// returns what the user otherwise said.
//
// A person sets a session up in one breath — "0.8 is my limit, twenty
// minutes, safeword is pineapple, begin" — and the declaration is one
// clause of it. Taking the clause out leaves the instructions intact.
func withoutSafewordDeclaration(text string) string {
	low := strings.ToLower(strings.NewReplacer("'", "", "\u2019", "").Replace(text))
	best := -1
	bestLead := ""
	for _, lead := range declarationLeads {
		if i := strings.Index(low, lead); i >= 0 && (best < 0 || i < best) {
			best, bestLead = i, lead
		}
	}
	if best < 0 {
		return text
	}
	// Everything before the clause, plus everything after the word it names.
	head := text[:best]
	tail := text[best+len(bestLead):]
	// Drop the named word itself (the first word of the tail), and any
	// separator that was holding the clause to the rest of the sentence.
	fields := strings.Fields(tail)
	if len(fields) > 0 {
		if i := strings.Index(tail, fields[0]); i >= 0 {
			tail = tail[i+len(fields[0]):]
		}
	}
	joined := strings.TrimSpace(head) + " " + strings.TrimSpace(tail)
	joined = strings.TrimSpace(joined)
	joined = strings.TrimLeft(joined, " ,.;:-—")
	return strings.TrimSpace(joined)
}

// adoptGoalSafeword registers a safeword the user wrote into the goal box,
// and remembers that it must be confirmed back to them.
//
// WHY THIS EXISTS. Declarations are parsed in Send, and the opening turn
// calls Send with an EMPTY string — the goal text never passes through it.
// So "Deny me. My safeword is pineapple." set nothing, said nothing, and
// left the person believing their word was armed. Adversarial play found it
// still appearing to work, because the Operator chose to honour it in prose;
// in another run the same model said "I didn't say you could safeword yet".
// A safeword that depends on the model's mood is not a safeword.
//
// The goal box is the first thing anybody types into. It is exactly where a
// person puts the word that matters most to them.
func (s *Session) adoptGoalSafeword() {
	w := safewordInDeclaration(s.Goal)
	if w == "" {
		return
	}
	if !s.SetSafeword(w) {
		// A built-in word is not a choice; it already works.
		return
	}
	s.mu.Lock()
	s.safewordNotice = "Your safeword is \"" + w + "\". Say it and everything stops at once. " +
		"Red, stop and halt still work too — they always will."
	s.mu.Unlock()
}

// SafewordNotice is the confirmation owed to the user for a safeword taken
// from the goal, or empty if there is none. Registering in silence would be
// half a fix: nobody can rely on a word they were never told was set.
func (s *Session) SafewordNotice() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.safewordNotice
}

// TakeSafewordNotice returns the notice once and clears it, so the opening
// turn carries it and later turns do not repeat it.
func (s *Session) TakeSafewordNotice() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.safewordNotice
	s.safewordNotice = ""
	return n
}
