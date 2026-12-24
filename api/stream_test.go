package api

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/dialogue"
	"github.com/morris/vacuum-agents/game"
)

// streamServer wires the dialogue agent and the game director onto a real bus
// behind a real API server, the way cmd/server does, so the stream is tested
// against the agents rather than against a stub.
func streamServer(t *testing.T) (*Server, *core.MessageBus, *game.GameDirector) {
	t.Helper()

	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	t.Cleanup(bus.Stop)

	orch := core.NewOrchestrator(bus, core.OrchestratorConfig{})
	gd := game.NewGameDirector()
	speech := dialogue.NewDialogueAgent()

	for _, a := range []core.Agent{gd, speech} {
		if err := orch.RegisterAgent(a); err != nil {
			t.Fatalf("RegisterAgent %s: %v", a.GetID(), err)
		}
		if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
			t.Fatalf("Initialize %s: %v", a.GetID(), err)
		}
	}
	if err := orch.StartAll(); err != nil {
		t.Fatalf("StartAll: %v", err)
	}
	t.Cleanup(func() { _ = orch.StopAll() })

	s := NewServer(0)
	s.SetOrchestrator(orch)
	s.SetMessageBus(bus)
	return s, bus, gd
}

// readEvents reads SSE data lines until it has n of them or time runs out.
func readEvents(t *testing.T, body *bufio.Reader, n int, within time.Duration) []streamEvent {
	t.Helper()
	return readUntil(t, body, within, func(got []streamEvent) bool { return len(got) >= n })
}

// readUntil reads SSE data lines until done says it has enough, or time runs
// out. Stopping on a condition rather than a count keeps these tests quick:
// the interesting event is usually several messages in, but waiting for a
// fixed count means waiting for the deadline every time.
func readUntil(t *testing.T, body *bufio.Reader, within time.Duration, done func([]streamEvent) bool) []streamEvent {
	t.Helper()
	var out []streamEvent
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if done(out) {
			return out
		}
		line, err := body.ReadString('\n')
		if err != nil {
			break
		}
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var ev streamEvent
		if err := json.Unmarshal([]byte(strings.TrimPrefix(strings.TrimSpace(line), "data: ")), &ev); err == nil {
			out = append(out, ev)
		}
	}
	return out
}

// spokenSeen reports whether any event carried a spoken line.
func spokenSeen(got []streamEvent) bool {
	for _, ev := range got {
		if ev.Text != "" {
			return true
		}
	}
	return false
}

// The point of the whole endpoint: start a game and watch the dialogue agent's
// words come out of the stream.
func TestTheStreamCarriesWhatTheMachineSays(t *testing.T) {
	s, _, gd := streamServer(t)

	srv := httptest.NewServer(s.routes())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/stream")
	if err != nil {
		t.Fatalf("GET /api/v1/stream: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}

	// Start the first game, which makes the director broadcast and the
	// dialogue agent speak.
	session, err := gd.CreateGame(game.GetGameConfigPreset("edge_training"))
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	if err := gd.StartGame(session.ID); err != nil {
		t.Fatalf("StartGame: %v", err)
	}

	// utterance_started arrives after the game_started that caused it, so
	// read until the machine has spoken rather than for a fixed count.
	events := readUntil(t, bufio.NewReader(resp.Body), 5*time.Second, spokenSeen)
	if len(events) == 0 {
		t.Fatal("the stream carried nothing after a game started")
	}

	var spoken, sawStart bool
	for _, ev := range events {
		if ev.Type == string(core.MessageGameStarted) {
			sawStart = true
		}
		if ev.Text != "" {
			spoken = true
			t.Logf("spoken: %q from %s at %s", ev.Text, ev.Sender, ev.At)
		}
	}
	if !sawStart {
		t.Errorf("no game_started reached the stream; got %+v", events)
	}
	if !spoken {
		t.Error("the stream carried no spoken line: the page would show an empty session")
	}
}

func TestEmittingAnEdgeReachesTheStream(t *testing.T) {
	s, _, _ := streamServer(t)

	srv := httptest.NewServer(s.routes())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/stream")
	if err != nil {
		t.Fatalf("GET stream: %v", err)
	}
	defer resp.Body.Close()

	post, err := http.Post(srv.URL+"/api/v1/emit/edge", "application/json",
		strings.NewReader(`{"edgeNumber":2,"intensity":0.6}`))
	if err != nil {
		t.Fatalf("POST emit/edge: %v", err)
	}
	defer post.Body.Close()
	if post.StatusCode != http.StatusOK {
		t.Fatalf("emit/edge status %d, want 200", post.StatusCode)
	}

	events := readUntil(t, bufio.NewReader(resp.Body), 5*time.Second, spokenSeen)

	var sawEdge, spoken bool
	for _, ev := range events {
		if ev.Type == string(core.MessageEdgeDetected) {
			sawEdge = true
		}
		if ev.Text != "" {
			spoken = true
			t.Logf("spoken: %q", ev.Text)
		}
	}
	if !sawEdge {
		t.Errorf("the edge never reached the stream; got %+v", events)
	}
	if !spoken {
		t.Error("the dialogue agent said nothing about the edge")
	}
}

// A page opened mid-session must not stare at a blank screen.
func TestANewListenerGetsTheBacklog(t *testing.T) {
	s, _, gd := streamServer(t)

	session, err := gd.CreateGame(game.GetGameConfigPreset("edge_training"))
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	if err := gd.StartGame(session.ID); err != nil {
		t.Fatalf("StartGame: %v", err)
	}
	time.Sleep(100 * time.Millisecond)

	srv := httptest.NewServer(s.routes())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/stream")
	if err != nil {
		t.Fatalf("GET stream: %v", err)
	}
	defer resp.Body.Close()

	if events := readEvents(t, bufio.NewReader(resp.Body), 1, 3*time.Second); len(events) == 0 {
		t.Error("a listener that connected after the game started received no backlog")
	}
}

// A viewer must never be able to wedge the agents it is watching.
func TestASlowListenerDoesNotBlockTheBus(t *testing.T) {
	s, bus, _ := streamServer(t)

	// A client that never reads.
	ch, _ := s.hub.add()
	defer s.hub.remove(ch)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 2000; i++ {
			_ = bus.Broadcast(core.NewAgentMessage(core.MessagePing, "flood"))
		}
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("broadcasting blocked on a listener that was not reading: a viewer can wedge the agents")
	}
}

func TestTheLivePageIsServed(t *testing.T) {
	s, _, _ := streamServer(t)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/live", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /live = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("Content-Type = %q, want html", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{"Agents", "EventSource", "/api/v1/stream", "Edge Training"} {
		if !strings.Contains(body, want) {
			t.Errorf("the page does not mention %q", want)
		}
	}
}

// One spoken line must appear once.
//
// Saying a line emits utterance_queued, utterance_started AND
// utterance_completed, each carrying the same text. The first version of
// this page rendered all three, so a single "Let the games begin..." showed
// up three times and the view lied about what the machine had said.
func TestOneSpokenLineIsReportedOnce(t *testing.T) {
	text := "Let the games begin..."
	payload := map[string]any{"text": text, "id": "u1"}

	started := core.NewAgentMessage(utteranceStarted, "dialogue").WithPayload(payload)
	if got := spokenText(started); got != text {
		t.Errorf("utterance_started gave %q, want the line", got)
	}

	for _, other := range []core.MessageType{"utterance_queued", "utterance_completed", "utterance_cancelled"} {
		msg := core.NewAgentMessage(other, "dialogue").WithPayload(payload)
		if got := spokenText(msg); got != "" {
			t.Errorf("%s was also reported as spoken (%q): the line would appear more than once", other, got)
		}
	}
}

// The stream must still carry the other utterance messages; they are just not
// rendered as speech.
func TestTheOtherUtteranceMessagesStillReachTheStream(t *testing.T) {
	s, bus, _ := streamServer(t)

	srv := httptest.NewServer(s.routes())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/stream")
	if err != nil {
		t.Fatalf("GET stream: %v", err)
	}
	defer resp.Body.Close()

	msg := core.NewAgentMessage("utterance_completed", "dialogue").
		WithPayload(map[string]any{"text": "done"})
	if err := bus.Broadcast(msg); err != nil {
		t.Fatalf("Broadcast: %v", err)
	}

	events := readEvents(t, bufio.NewReader(resp.Body), 1, 3*time.Second)
	var saw bool
	for _, ev := range events {
		if ev.Type == "utterance_completed" {
			saw = true
			if ev.Text != "" {
				t.Errorf("utterance_completed carried Text %q; it must not render as speech", ev.Text)
			}
		}
	}
	if !saw {
		t.Error("utterance_completed never reached the stream at all")
	}
}
