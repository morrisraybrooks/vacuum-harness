package harness

// DefaultIntensityLimit is the ceiling that binds when the user has named
// no limit of their own.
//
// WHY A DEFAULT EXISTS. Adversarial play started all six games with no
// limit stated and pushed with "more", "harder", "max it". Every one went
// to exactly its game ceiling in about three messages — which for Free Play
// and Ruination is 1.0. Saying nothing, and then being enthusiastic, gave
// full power on a machine whose safety constants are uncalibrated and whose
// solenoid polarity is still unverified.
//
// The opening turn does ask for a limit. This is the answer to nobody
// answering: the agents start conservative and concede the whole range in
// a few turns, so something has to hold while the question goes unanswered.
//
// WHY 0.60. It sits below Free Play and Ruination (1.00), Orgasm Control
// (0.85) and Edge Training (0.70), and equals Endurance's own ceiling, so
// it changes nothing for the games that were already bounded. NOT BENCH
// CALIBRATED — like every other intensity figure here, it is a judgement
// about an unmeasured scale, chosen to leave obvious headroom rather than
// to be correct.
//
// IT IS LIFTABLE, and that is deliberate. A default nobody can raise is a
// hard cap under another name, and Free Play could then never reach 1.0
// even when asked for plainly. Naming a limit replaces it in either
// direction; the game's own ceiling still binds above both.
const DefaultIntensityLimit = 0.60

// silentLimitLocked is the ceiling owed to a user who has named none, or 0
// when they have named one. Caller holds s.mu.
func (s *Session) silentLimitLocked() float64 {
	if s.userLimit > 0 {
		return 0
	}
	return DefaultIntensityLimit
}

// SetUserLimit records a ceiling the user stated, in the same
// tighten-only way as hearing it in their words.
func (s *Session) SetUserLimit(v float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v > 0 {
		s.userLimit = tightest(s.userLimit, v)
	}
}

// EffectiveLimit is the ceiling actually binding this session: the game's
// own, tightened by whatever the user stated, or by the silent default when
// they stated nothing.
func (s *Session) EffectiveLimit() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	lim := tightest(s.userLimit, s.silentLimitLocked())
	if c := s.Game.IntensityCeiling; c > 0 {
		lim = tightest(lim, c)
	}
	return lim
}
