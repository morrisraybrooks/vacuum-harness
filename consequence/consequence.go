// Package consequence provides types for the consequence system
// This package exists to satisfy import requirements
package consequence

// Consequence represents a consequence action
type Consequence struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// NewConsequence creates a new Consequence
func NewConsequence() *Consequence {
	return &Consequence{}
}
