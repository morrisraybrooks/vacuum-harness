package harness

import (
	"context"
	"fmt"
	"sync"

	"github.com/morris/vacuum-agents/llm"
)

// Manager owns the live chat sessions. It is safe for concurrent use by the
// HTTP handlers.
type Manager struct {
	mu       sync.Mutex
	sessions map[string]*Session
	seq      int
	client   *llm.Client
	newExec  func() Executor
	persona  string
	sup      *Supervisor
}

// SetLLMClient updates the LLM client used by the manager. This allows
// dynamic configuration of the LLM settings (API key, model, etc.) without
// restarting the server.
func (m *Manager) SetLLMClient(client *llm.Client) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.client = client
}

// NewManager builds a session manager. newExec supplies a fresh executor per
// session (default: dry-run LogExecutor). persona overrides the default voice.
func NewManager(client *llm.Client, newExec func() Executor, persona string) *Manager {
	if newExec == nil {
		newExec = func() Executor { return NewLogExecutor(500) }
	}
	return &Manager{
		sessions: make(map[string]*Session),
		client:   client,
		newExec:  newExec,
		persona:  persona,
	}
}

// Create starts a new free-play session for a goal and returns it.
func (m *Manager) Create(goal string) *Session {
	return m.CreateGame(goal, "")
}

// CreateGame starts a new session running the game with gameKey (empty or
// "free" means free play), optionally with an extra user goal.
func (m *Manager) CreateGame(goal, gameKey string) *Session {
	game, _ := GameByKey(gameKey)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	id := fmt.Sprintf("sess-%d", m.seq)
	s := NewGameSession(id, goal, game, m.client, m.newExec(), m.persona)
	if m.sup != nil {
		s.SetSupervisor(m.sup)
	}
	m.sessions[id] = s
	return s
}

// SetSupervisor gives every session created from here on the same pressure
// supervisor. One machine, one sensor, one supervisor: sessions share it the
// way they already share the executor.
func (m *Manager) SetSupervisor(sup *Supervisor) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sup = sup
}

// Get returns a session by id.
func (m *Manager) Get(id string) (*Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	return s, ok
}

// Send routes a user message to a session and returns the machine's reply.
func (m *Manager) Send(ctx context.Context, id, text string) (Turn, error) {
	s, ok := m.Get(id)
	if !ok {
		return Turn{}, fmt.Errorf("no such session %q", id)
	}
	return s.Send(ctx, text)
}
