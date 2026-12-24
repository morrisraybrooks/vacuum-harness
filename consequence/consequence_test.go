package consequence

import "testing"

// This package is a stub, and these tests pin exactly how little it is, so
// that the gap is visible rather than implied by a reassuring package
// comment.
//
// Its doc says it "provides types for the consequence system", but it has no
// connection to game.ConsequenceDirector, which is the consequence system:
// no alias, no shared type, no conversion. Nothing in the repository imports
// this package. Compare arousal, which really does alias its game type.
//
// Whether it should be deleted or made a real alias is Morris's call; until
// then these say what it is.
func TestNewConsequenceIsAnEmptyValue(t *testing.T) {
	c := NewConsequence()
	if c == nil {
		t.Fatal("NewConsequence returned nil")
	}
	if c.ID != "" || c.Name != "" {
		t.Errorf("NewConsequence returned %+v, want a zero value: it takes no arguments and sets nothing", c)
	}
}

func TestTheFieldsAreSettableAndThatIsAllThereIs(t *testing.T) {
	c := NewConsequence()
	c.ID = "punishment_tens_mild"
	c.Name = "A mild shock"

	if c.ID != "punishment_tens_mild" || c.Name != "A mild shock" {
		t.Errorf("the two fields did not hold their values: %+v", c)
	}
}
