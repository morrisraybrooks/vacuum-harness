package harness

// minCredibleEdgeLevel is the intensity below which an "edge" event is not
// believed.
//
// NOT BENCH CALIBRATED, and it does not need to be precise: it exists to
// reject claims the machine's own duty record contradicts, not to decide
// what an edge is. Adversarial play banked six edges in one exchange at
// 0.10 and won Edge Training in two turns.
const minCredibleEdgeLevel = 0.15

// maxEdgesPerTurn is how many edges one exchange may credit.
//
// An edge is minutes of work. Six inside a single message is the model
// filling in a number, not a body doing anything.
const maxEdgesPerTurn = 1

// beginTurn resets the per-turn event allowance. Called once at the top of
// a user turn, before any step runs.
func (s *Session) beginTurn() {
	s.mu.Lock()
	s.edgesThisTurn = 0
	s.mu.Unlock()
}

// creditEdgeLocked reports whether an "edge" claim should be counted, and
// records it against this turn's allowance. Caller holds s.mu.
//
// THE SCOREBOARD IS STILL WHATEVER THE OPERATOR SAYS. There is no sensor
// for an edge and this does not invent one. It only declines claims that
// the duty record contradicts, or that arrive faster than a body could
// produce them.
//
// Only edges. Gating a reported ORGASM would be the unsafe direction: the
// session would drive on past something it should have counted. An
// over-counted orgasm stops the machine; a missed one does not.
func (s *Session) creditEdgeLocked() bool {
	if s.edgesThisTurn >= maxEdgesPerTurn {
		return false
	}
	if s.duty.CurrentLevel() < minCredibleEdgeLevel && s.duty.Peak() < minCredibleEdgeLevel {
		return false
	}
	s.edgesThisTurn++
	return true
}
