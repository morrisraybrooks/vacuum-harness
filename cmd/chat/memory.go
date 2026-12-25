package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/harness"
	"github.com/morris/vacuum-agents/knowledge"
)

// chatMemory remembers the sessions this console actually plays.
//
// The play happens here, and for the life of this console it remembered
// nothing: the machine kept no record of anything it had ever done.
//
// What a session is worth remembering: the game, the goal, the peak it
// actually reached, the edges, the orgasms, the phase it ended in, and how
// it ended.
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
	// Detail is the Monitor's own words for WHY a fault fired. Empty for
	// every other ending.
	Detail     string
	Word       string // the safeword that ended it, if one did
	SecondsRun int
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
		"detail":    out.Detail,
		"word":      out.Word,
		"seconds":   out.SecondsRun,
		"endedAt":   time.Now().UTC().Format(time.RFC3339),
	})
	if err := m.kg.EndSession(id); err != nil {
		log.Printf("chat history: end %s: %v", id, err)
	}
}

// outcomeOf reads what a session is worth remembering, off the session
// itself. Every accessor here already existed for the status endpoint.
func outcomeOf(s *harness.Session, fallback string) chatOutcome {
	p := s.Progress()
	// The session knows how it ended; the handler only knows which door it
	// came through. A safeword stop reaching handleSend was being filed as
	// "session finished", which is the one answer a history must not give.
	reason := s.EndReason()
	if reason == "" {
		reason = fallback
	}
	return chatOutcome{
		Peak:       s.Peak(),
		Edges:      p.Edges,
		Orgasms:    p.Orgasms,
		Phase:      s.Plan().Phase,
		Reason:     reason,
		Detail:     s.EndDetail(),
		Word:       s.EndWord(),
		SecondsRun: int(s.Duration().Seconds()),
	}
}

// pastSession is one finished session, as the history remembers it.
type pastSession struct {
	ID      string  `json:"id"`
	Game    string  `json:"game"`
	Goal    string  `json:"goal"`
	Peak    float64 `json:"peak"`
	Edges   int     `json:"edges"`
	Orgasms int     `json:"orgasms"`
	Phase   string  `json:"phase"`
	Reason  string  `json:"reason"`
	Detail  string  `json:"detail"`
	Word    string  `json:"word"`
	Seconds int     `json:"seconds"`
	EndedAt string  `json:"endedAt"`
}

// Recent returns the last n finished sessions, newest first.
//
// Only finished ones. A session still running has no ending, so it has
// nothing to tell you, and listing it with a blank reason would read like a
// session that ended for no reason.
func (m *chatMemory) Recent(n int) []pastSession {
	if !m.Available() || n <= 0 {
		return nil
	}
	// Both halves: the start carries the game and the goal, the end carries
	// what happened. They are matched by session id.
	evs, err := m.kg.GetEventsByCategory("session", n*4+40)
	if err != nil {
		log.Printf("chat history: read: %v", err)
		return nil
	}

	starts := map[string]map[string]interface{}{}
	var out []pastSession
	// Oldest first so a start is seen before its end; reversed at the end.
	for i := len(evs) - 1; i >= 0; i-- {
		e := evs[i]
		id, _ := e.Data["sessionId"].(string)
		if id == "" {
			continue
		}
		switch {
		case strings.Contains(e.Name, "started"):
			starts[id] = e.Data
		case strings.Contains(e.Name, "ended"):
			p := pastSession{
				ID:      id,
				Peak:    f(e.Data, "peak"),
				Edges:   i0(e.Data, "edges"),
				Orgasms: i0(e.Data, "orgasms"),
				Phase:   str(e.Data, "phase"),
				Reason:  str(e.Data, "reason"),
				Detail:  str(e.Data, "detail"),
				Word:    str(e.Data, "word"),
				Seconds: i0(e.Data, "seconds"),
				EndedAt: str(e.Data, "endedAt"),
			}
			if s := starts[id]; s != nil {
				p.Game = str(s, "game")
				p.Goal = str(s, "goal")
			}
			out = append(out, p)
		}
	}
	// Newest first.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func str(m map[string]interface{}, k string) string {
	s, _ := m[k].(string)
	return s
}

func f(m map[string]interface{}, k string) float64 {
	switch v := m[k].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	}
	return 0
}

func i0(m map[string]interface{}, k string) int {
	switch v := m[k].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}
