package game

import (
	"strings"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// running builds a started game from a config, so the penalty can be
// exercised the way AddOrgasm really reaches it.
func running(t *testing.T, cfg GameConfig) (*GameDirector, string) {
	t.Helper()
	d := newReadyDirector(t)
	s, err := d.CreateGame(cfg)
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	if err := d.StartGame(s.ID); err != nil {
		t.Fatalf("StartGame: %v", err)
	}
	return d, s.ID
}

// newReadyDirector returns an initialised director; CreateGame refuses
// with "game director not ready" otherwise.
func newReadyDirector(t *testing.T) *GameDirector {
	t.Helper()
	d := NewGameDirector()
	if err := d.Initialize(core.DefaultAgentConfig(d.GetID(), d.GetName(), d.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	// isReady is set by Start, not Initialize; createGameLocked refuses
	// with "game director not ready" until then.
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = d.Stop() })
	return d
}

func progressOf(t *testing.T, d *GameDirector, id string) GameProgress {
	t.Helper()
	d.mu.RLock()
	defer d.mu.RUnlock()
	s, ok := d.activeSessions[id]
	if !ok {
		t.Fatalf("session %s is gone", id)
	}
	return s.Progress
}

// ORGASMPENALTY WAS SET BY EVERY PRESET AND ENFORCED BY NOTHING. AddOrgasm
// counted the orgasm and applied a score penalty when UseScoring was on;
// the configured consequence — end_game, reset_progress, penalty, none —
// was never consulted. An orgasm in edge training cost exactly nothing.
func TestEndGamePenaltyEndsTheGameAsADefeat(t *testing.T) {
	cfg := GetGameConfigPreset("edge_training")
	if cfg.OrgasmPenalty != string(PenaltyEndGame) {
		t.Fatalf("precondition: edge training should ask for end_game, got %q", cfg.OrgasmPenalty)
	}
	d, id := running(t, cfg)

	if err := d.AddOrgasm(id, 0); err != nil {
		t.Fatalf("AddOrgasm: %v", err)
	}

	// The game ends on another goroutine, because UpdateProgress holds the
	// director's lock across its callback.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		d.mu.RLock()
		s, live := d.activeSessions[id]
		var state GameState
		var outcome GameOutcome
		if live {
			state, outcome = s.State, s.Outcome
		}
		d.mu.RUnlock()

		if !live || state == GameStateGameOver || state == GameStateDefeat {
			if live && outcome != OutcomeDefeat {
				t.Errorf("the game ended as %q, want defeat", outcome)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Error("an orgasm in edge training did not end the game")
}

// reset_progress must clear what was earned, and must NOT erase the record
// that the orgasm happened — otherwise a second one looks like the first.
func TestResetProgressPenaltyClearsEdgesButKeepsTheCount(t *testing.T) {
	cfg := GetGameConfigPreset("denial")
	if cfg.OrgasmPenalty != string(PenaltyResetProgress) {
		t.Fatalf("precondition: denial should ask for reset_progress, got %q", cfg.OrgasmPenalty)
	}
	d, id := running(t, cfg)

	for i := 0; i < 4; i++ {
		if err := d.AddEdge(id); err != nil {
			t.Fatalf("AddEdge: %v", err)
		}
	}
	if got := progressOf(t, d, id).EdgesAchieved; got != 4 {
		t.Fatalf("precondition: expected 4 edges, got %d", got)
	}

	if err := d.AddOrgasm(id, 0); err != nil {
		t.Fatalf("AddOrgasm: %v", err)
	}
	// Wait out any asynchronous ending. checkCompletion ends a game on an
	// orgasm from a goroutine, so reading immediately reports a session
	// that is about to be removed as healthy — this test passed that way
	// before the wait was added.
	time.Sleep(80 * time.Millisecond)

	p := progressOf(t, d, id)
	if p.EdgesAchieved != 0 {
		t.Errorf("reset_progress left %d edges standing", p.EdgesAchieved)
	}
	if p.OrgasmCount != 1 {
		t.Errorf("reset_progress erased the orgasm from the record: count = %d", p.OrgasmCount)
	}
}

// "none" counts it and does nothing else. Free play and ruination rely on
// this: an orgasm there is the point, not a fault.
func TestNonePenaltyLeavesTheGameAlone(t *testing.T) {
	cfg := GetGameConfigPreset("free_play")
	d, id := running(t, cfg)

	for i := 0; i < 3; i++ {
		_ = d.AddEdge(id)
	}
	if err := d.AddOrgasm(id, 0); err != nil {
		t.Fatalf("AddOrgasm: %v", err)
	}
	time.Sleep(80 * time.Millisecond) // nothing should end in here

	p := progressOf(t, d, id)
	if p.OrgasmCount != 1 {
		t.Errorf("the orgasm was not counted: %d", p.OrgasmCount)
	}
	if p.EdgesAchieved != 3 {
		t.Errorf("free play reset progress on an orgasm: %d edges", p.EdgesAchieved)
	}
	d.mu.RLock()
	state := d.activeSessions[id].State
	d.mu.RUnlock()
	if state != GameStateRunning {
		t.Errorf("free play ended on an orgasm; state = %q", state)
	}
}

// AN UNRECOGNISED VALUE MUST NOT SILENTLY MEAN "none".
//
// That is how OrgasmPenalty went unnoticed: a value nothing matched looked
// exactly like a game with no consequence. A typo must be loud.
func TestAnUnknownPenaltyIsRejectedAtCreation(t *testing.T) {
	cfg := GetGameConfigPreset("edge_training")
	cfg.OrgasmPenalty = "slap_on_the_wrist"

	d := newReadyDirector(t)
	_, err := d.CreateGame(cfg)
	if err == nil {
		t.Fatal("a game with an unrecognised orgasm penalty was accepted")
	}
	if !strings.Contains(err.Error(), "orgasm penalty") {
		t.Errorf("rejected for the wrong reason: %v", err)
	}
}

// An empty value is the one real exception: "easy" never set it, so empty
// has to mean something, and it means none.
func TestAnEmptyPenaltyMeansNone(t *testing.T) {
	cfg := GetGameConfigPreset("easy")
	d := newReadyDirector(t)
	if _, err := d.CreateGame(cfg); err != nil {
		t.Errorf("the easy preset no longer validates: %v", err)
	}
	if got := orgasmPenaltyOf(cfg); got != PenaltyNone {
		t.Errorf("an empty penalty resolved to %q, want none", got)
	}
}

// THE RATCHET. Every preset's value must be one the switch handles, or it
// is decorative again.
func TestEveryPresetAsksForAPenaltyWeImplement(t *testing.T) {
	names := []string{"free_play", "easy", "edge_training", "denial_training",
		"orgasm_control", "endurance_test", "ruin"}
	for _, n := range names {
		cfg := GetGameConfigPreset(n)
		switch orgasmPenaltyOf(cfg) {
		case PenaltyNone, PenaltyScore, PenaltyResetProgress, PenaltyEndGame:
		default:
			t.Errorf("preset %q asks for orgasm penalty %q, which nothing implements",
				n, cfg.OrgasmPenalty)
		}
	}
}

// Ending the game runs on another goroutine precisely because
// UpdateProgress holds d.mu across its callback. If that is ever made a
// direct call, this hangs rather than failing quietly.
func TestTheEndGamePenaltyDoesNotDeadlock(t *testing.T) {
	d, id := running(t, GetGameConfigPreset("edge_training"))

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = d.AddOrgasm(id, 0)
	}()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("AddOrgasm deadlocked ending the game from inside UpdateProgress")
	}
}

// A KNOWN, DELIBERATE GAP, RECORDED SO IT IS NOT MISTAKEN FOR WORKING.
//
// PenaltyScore docks the score only when Config.UseScoring is set, and no
// preset sets it — orgasm_control asks for this penalty and gets nothing.
// Enabling scoring changes every game's behaviour, so it is a decision, not
// a fix to slip in here.
//
// When scoring is turned on, this test fails and should be deleted.
func TestScorePenaltyIsInertWhileScoringIsOff(t *testing.T) {
	cfg := GetGameConfigPreset("orgasm_control")
	if orgasmPenaltyOf(cfg) != PenaltyScore {
		t.Fatalf("precondition: orgasm control should ask for a score penalty, got %q", cfg.OrgasmPenalty)
	}
	if cfg.UseScoring {
		t.Fatal("scoring is on now — the score penalty works, so delete this test")
	}

	d, id := running(t, cfg)
	if err := d.AddOrgasm(id, 0); err != nil {
		t.Fatalf("AddOrgasm: %v", err)
	}
	time.Sleep(80 * time.Millisecond)

	p := progressOf(t, d, id)
	if p.OrgasmCount != 1 {
		t.Errorf("the orgasm was not counted: %d", p.OrgasmCount)
	}
	if p.Score != 0 {
		t.Errorf("score moved to %.0f with scoring off — this test is out of date", p.Score)
	}
}

// Every preset currently has scoring off, which is why the gap above
// matters at all. If that changes, the gap closes.
func TestNoPresetEnablesScoring(t *testing.T) {
	for _, n := range []string{"free_play", "easy", "edge_training",
		"denial_training", "orgasm_control", "endurance_test", "ruin"} {
		if GetGameConfigPreset(n).UseScoring {
			t.Errorf("preset %q now enables scoring — revisit PenaltyScore", n)
		}
	}
}
