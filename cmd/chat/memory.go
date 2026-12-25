package main

import (
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/harness"
	"github.com/morris/vacuum-agents/knowledge"
)

// chatMemory remembers the sessions this console actually plays.
//
// The agent server held the only knowledge graph, recording the sessions
// started through its API. Nobody started those. The play happens here, and
// here remembered nothing — so the honest state of the machine's memory was
// an empty database that looked like a working one.
//
// Deploying that server to the device would not have fixed it: the two
// programs shared no state, so it would have gone on recording its own empty
// sessions while this one kept forgetting, and the device would have gained
// a second process able to open the same pump with no lock between them.
// The server is gone. This is the record now.
type chatMemory struct {
	kg *knowledge.KnowledgeGraph

	mu    sync.Mutex
	ended map[string]bool
}

// Available reports whether anything is actually being written. Nil-safe,
// because the console must play with no database: a store that failed to
// open is a reason to lose the history, never a reason to lose the session.
func (m *chatMemory) Available() bool { return m != nil && m.kg != nil }

// chatMemoryPath is where the console's history lives.
func chatMemoryPath() string {
	if p := os.Getenv("CHAT_DB"); p != "" {
		return p
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, ".vacuum-chat-history.db")
	}
	return "chat-history.db"
}

// openChatMemory opens the store, and says so loudly if it cannot.
//
// It returns a usable empty memory rather than an error, so a failure here
// costs the history and nothing else. It logs twice, because a silent
// failure here looks exactly like a machine with nothing to remember yet.
func openChatMemory(path string) *chatMemory {
	m := &chatMemory{ended: map[string]bool{}}
	kg, err := knowledge.NewKnowledgeGraph(knowledge.KnowledgeGraphConfig{
		DatabasePath: path,
		CacheSize:    256,
		CacheEnabled: true,
	})
	if err != nil {
		log.Printf("chat history: cannot open %s: %v", path, err)
		log.Printf("chat history: THIS SESSION WILL NOT BE REMEMBERED")
		return m
	}
	m.kg = kg
	log.Printf("chat history: remembering sessions in %s", path)
	return m
}

func (m *chatMemory) Close() {
	if !m.Available() {
		return
	}
	_ = m.kg.Close()
}

// Started records the opening of a session: what was asked for, and of
// which game.
func (m *chatMemory) Started(id, game, goal string) {
	if !m.Available() {
		return
	}
	if err := m.kg.StartSession(id, "owner", map[string]interface{}{
		"game":      game,
		"goal":      goal,
		"startedAt": time.Now().UTC().Format(time.RFC3339),
		"via":       "chat",
	}); err != nil {
		log.Printf("chat history: start %s: %v", id, err)
		return
	}
	_ = m.kg.AddEvent("session", "chat session started", map[string]interface{}{
		"sessionId": id, "game": game, "goal": goal,
	})
}

// chatOutcome is what a finished session is worth remembering for.
type chatOutcome struct {
	Peak    float64
	Edges   int
	Orgasms int
	Phase   string
	Reason  string
}

// Ended records the close of a session, ONCE.
//
// A session can finish by the STOP button, by the word "stop", or by the
// arc running out, and more than one of those can fire for the same
// session. A history that counts one session as three is worse than no
// history, because it reads as real.
func (m *chatMemory) Ended(id string, out chatOutcome) {
	if !m.Available() {
		return
	}
	m.mu.Lock()
	if m.ended[id] {
		m.mu.Unlock()
		return
	}
	m.ended[id] = true
	m.mu.Unlock()

	_ = m.kg.AddEvent("session", "chat session ended", map[string]interface{}{
		"sessionId": id,
		"peak":      out.Peak,
		"edges":     out.Edges,
		"orgasms":   out.Orgasms,
		"phase":     out.Phase,
		"reason":    out.Reason,
		"endedAt":   time.Now().UTC().Format(time.RFC3339),
	})
	if err := m.kg.EndSession(id); err != nil {
		log.Printf("chat history: end %s: %v", id, err)
	}
}

// outcomeOf reads what a session is worth remembering, off the session
// itself. Every accessor here already existed for the status endpoint.
func outcomeOf(s *harness.Session, reason string) chatOutcome {
	p := s.Progress()
	out := chatOutcome{Peak: s.Peak(), Edges: p.Edges, Orgasms: p.Orgasms, Reason: reason}
	out.Phase = s.Plan().Phase
	return out
}
