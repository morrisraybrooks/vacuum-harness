package harness

import "testing"

func TestParseReply_Clean(t *testing.T) {
	r, err := parseReply(`{"say":"hi there","actions":[{"type":"pulse","params":{"intensity":0.3,"duration_ms":1000}}],"done":false}`)
	if err != nil {
		t.Fatal(err)
	}
	if r.Say != "hi there" || len(r.Actions) != 1 || r.Actions[0].Type != ActionPulse || r.Done {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestParseReply_CodeFenced(t *testing.T) {
	r, err := parseReply("```json\n{\"say\":\"wrapped\",\"actions\":[],\"done\":true}\n```")
	if err != nil {
		t.Fatal(err)
	}
	if r.Say != "wrapped" || !r.Done {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestParseReply_SalvagesSayFromMalformed(t *testing.T) {
	// Stray bare element in actions makes strict JSON fail; "say" must still
	// come through, and no actions must be taken.
	bad := `{"say":"he said \"stop\" softly", "actions":["wait",{"seconds":2}], "done":false}`
	r, err := parseReply(bad)
	if err != nil {
		t.Fatal(err)
	}
	if r.Say != `he said "stop" softly` {
		t.Fatalf("salvage failed, got %q", r.Say)
	}
	if len(r.Actions) != 0 {
		t.Fatalf("malformed reply must take no actions, got %d", len(r.Actions))
	}
}

func TestParseReply_PlainTextFallback(t *testing.T) {
	r, _ := parseReply("just talking, no json here")
	if r.Say != "just talking, no json here" || !r.Done {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestLogExecutor_ValidatesAndStaysDryRun(t *testing.T) {
	e := NewLogExecutor(10)
	if e.Live() {
		t.Fatal("LogExecutor must not be live")
	}
	ok := e.Execute(Action{Type: ActionSetIntensity, Params: map[string]interface{}{"level": 0.5}})
	if !ok.OK || ok.Live {
		t.Fatalf("expected ok dry-run, got %+v", ok)
	}
	bad := e.Execute(Action{Type: ActionTens, Params: map[string]interface{}{"intensity": 5.0, "duration_ms": 100}})
	if bad.OK {
		t.Fatal("out-of-range tens intensity must fail validation")
	}
	if n := len(e.Log()); n != 2 {
		t.Fatalf("expected 2 logged, got %d", n)
	}
}

func TestMonitor_CheapPathNoLLMCall(t *testing.T) {
	// A nil-client Monitor must NOT dereference the client on a calm turn:
	// that proves the cheap path skips the LLM entirely.
	m := &Monitor{llm: nil}
	turn := Turn{Role: "machine", Text: "mmm good", Actions: nil}

	w, err := m.Review(nil, "goal", Game{}, Plan{Phase: "tease"}, "that feels nice", turn, false, Progress{})
	if err != nil || w.Decision != "continue" {
		t.Fatalf("calm turn should continue locally, got %+v err=%v", w, err)
	}

	stop, _ := m.Review(nil, "goal", Game{}, Plan{Phase: "tease"}, "stop", turn, false, Progress{})
	if stop.Decision != "stop" || !stop.Safeword {
		t.Fatalf("stop must halt locally, got %+v", stop)
	}
}

func TestHasConcern(t *testing.T) {
	yes := []string{"slow down", "too much", "wait", "that hurts", "can you ease up?", "no more"}
	no := []string{"mmm yes", "don't stop", "more please", "good", ""}
	for _, s := range yes {
		if !hasConcern(s) {
			t.Errorf("expected concern for %q", s)
		}
	}
	for _, s := range no {
		if hasConcern(s) {
			t.Errorf("did not expect concern for %q", s)
		}
	}
}
