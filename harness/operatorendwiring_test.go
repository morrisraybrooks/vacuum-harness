package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/llm"
)

// stubModel answers every completion with the same canned reply, so a test
// can drive the REAL Send path instead of a helper beside it.
func stubModel(t *testing.T, content string) *llm.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{"message": map[string]string{"role": "assistant", "content": content}},
			},
		})
	}))
	t.Cleanup(srv.Close)

	c, err := llm.New(llm.Config{
		BaseURL: srv.URL,
		Model:   "stub",
		APIKey:  "test",
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("stub client: %v", err)
	}
	return c
}

// THE REAL PATH RECORDS A REASON WHEN THE OPERATOR ENDS A SESSION.
//
// My first test for this fix called noteOperatorEndLocked directly, and a
// probe proved it worthless: deleting the call from sendInner's `ended`
// block broke nothing. That is the fourth time tonight a test of mine
// pinned a decision while leaving the wiring unpinned, so this one drives
// Send against a stub model that emits end_session, exactly as the
// Operator does.
func TestTheRealSendPathRecordsAnOperatorEnd(t *testing.T) {
	reply := `{"say":"done with you","actions":[{"type":"end_session"}],"done":true}`
	s := NewGameSession("t", "", Game{}, stubModel(t, reply), NewLogExecutor(40), "")
	s.mu.Lock()
	s.planning = false // skip the interactive planning stage
	s.needReplan = false
	s.mu.Unlock()

	if _, err := s.Send(context.Background(), "go"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if !s.Done() {
		t.Fatal("the Operator's end_session did not end the session")
	}
	if got := s.EndReason(); got == "" {
		t.Error("the real path recorded no reason; the history fallback would decide")
	}
}

// AND A LOST GAME DOWN THAT SAME PATH IS RECORDED AS LOST — the case that
// rendered green as "session finished".
func TestTheRealSendPathRecordsALossAsLost(t *testing.T) {
	reply := `{"say":"you lost","actions":[{"type":"end_session"}],"done":true}`
	s := NewGameSession("t", "", Game{}, stubModel(t, reply), NewLogExecutor(40), "")
	s.mu.Lock()
	s.planning = false
	s.needReplan = false
	s.outcome = "lost"
	s.mu.Unlock()

	if _, err := s.Send(context.Background(), "go"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got := s.EndReason(); got != EndLost {
		t.Errorf("a lost game recorded %q through the real path, want %q", got, EndLost)
	}
}

// THE PER-TURN EDGE CAP RESETS ON A REAL TURN, not just when a test calls
// beginTurn by hand.
//
// Wiring, not decision: creditEdgeLocked can be perfect and still useless
// if sendInner never resets the counter. Four tests of mine tonight pinned
// a decision and left the call site loose, so this one drives Send.
func TestTheEdgeAllowanceResetsOnEachRealTurn(t *testing.T) {
	reply := `{"say":"edge","events":["edge","edge","edge"],"done":true}`
	g := Game{Objective: "edge", TargetEdges: 99}
	s := NewGameSession("t", "edge me", g, stubModel(t, reply), NewLogExecutor(40), "")
	s.mu.Lock()
	s.planning = false
	s.needReplan = false
	s.mu.Unlock()
	s.duty.Level(time.Unix(0, 0), 0.5)

	for i := 0; i < 3; i++ {
		if _, err := s.Send(context.Background(), "go"); err != nil {
			t.Fatalf("Send %d: %v", i, err)
		}
	}

	// Three turns, three claims each. One credited per turn.
	if got := s.Progress().Edges; got != 3 {
		t.Errorf("edges = %d after three turns of three claims, want 3", got)
	}
}
