// Package consequence provides the consequence system: reward and punishment
// decisions during a session.
//
// It is a thin alias over game.ConsequenceDirector, the same way the arousal
// package aliases game.ArousalAnalyst. It used to declare its own
// Consequence{ID, Name} struct with no connection to the real consequence
// system at all, which nothing imported and nothing could use.
package consequence

import "github.com/morris/vacuum-agents/game"

// ConsequenceDirector is a type alias for game.ConsequenceDirector.
type ConsequenceDirector = game.ConsequenceDirector

// Consequence is a type alias for game.Consequence, one configured reward or
// punishment.
type Consequence = game.Consequence

// NewConsequenceDirector creates a new ConsequenceDirector.
func NewConsequenceDirector() *ConsequenceDirector {
	return game.NewConsequenceDirector()
}
