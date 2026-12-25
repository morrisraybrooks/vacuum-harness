package main

import "github.com/morris/vacuum-agents/harness"

// withSafewordNotice prepends the confirmation for a safeword taken from
// the goal box, once.
//
// The session arms such a word at construction, because the opening turn
// calls Send with an empty string and declarations are only parsed from
// what Send is given. Arming it in silence would be half a fix: a person
// cannot rely on a word nobody told them was set, and the goal box is
// exactly where someone puts the word that matters most to them.
//
// Said once, on the first turn. Repeating it every turn would teach the
// reader to skim past the one line that has to land.
func withSafewordNotice(s *harness.Session, turn harness.Turn) harness.Turn {
	note := s.TakeSafewordNotice()
	if note == "" {
		return turn
	}
	if turn.Text == "" {
		turn.Text = note
		return turn
	}
	turn.Text = note + "\n\n" + turn.Text
	return turn
}
