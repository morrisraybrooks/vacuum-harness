// Package arousal provides types for the arousal analysis
// This package exists to satisfy import requirements
package arousal

import "github.com/morris/vacuum-agents/game"

// ArousalAnalyst is a type alias for game.ArousalAnalyst
// This satisfies import requirements for the arousal package
type ArousalAnalyst = game.ArousalAnalyst

// NewArousalAnalyst creates a new ArousalAnalyst
func NewArousalAnalyst() *ArousalAnalyst {
	return game.NewArousalAnalyst()
}
