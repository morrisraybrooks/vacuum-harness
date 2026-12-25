package main

import (
	"log"
	"os"

	"github.com/morris/vacuum-agents/knowledge"
)

// recorder is the server's memory: the knowledge graph, wrapped so that not
// having one is an ordinary state rather than a crash.
//
// NOTHING IN THIS SYSTEM REMEMBERED ANYTHING. knowledge/graph.go is the only
// file in the repo that touches SQLite, and its only caller was the
// abandoned root main.go, which registers no real agents. Every session
// cmd/server ran — every game, every veto, every orgasm — vanished when the
// process exited.
//
// IT DEGRADES, IT DOES NOT DIE. go-sqlite3 needs cgo, and a cross-compiled
// arm64 binary defaults to CGO_ENABLED=0: it links clean and then fails at
// runtime with "requires cgo to work. This is a stub". The machine is the
// point and the history is not, so a build that cannot persist still runs,
// says plainly that it is not recording, and never pretends otherwise.
type recorder struct {
	kg *knowledge.KnowledgeGraph
}

// openRecorder opens the graph at path. A failure is reported and swallowed:
// the caller gets a recorder that records nothing.
//
// An empty path disables persistence deliberately, which is not a fault and
// is not logged as one.
func openRecorder(path string) *recorder {
	if path == "" {
		log.Printf("knowledge: no database path set, this session will not be remembered")
		return &recorder{}
	}

	kg, err := knowledge.NewKnowledgeGraph(knowledge.DefaultKnowledgeGraphConfig(path))
	if err != nil {
		// Loudly. A silent fallback here is how someone ends up believing
		// months of sessions were saved.
		log.Printf("knowledge: cannot open %q (%v)", path, err)
		log.Printf("knowledge: RUNNING WITHOUT PERSISTENCE — nothing will be remembered")
		return &recorder{}
	}

	log.Printf("knowledge: remembering sessions in %s", path)
	return &recorder{kg: kg}
}

// Available reports whether anything is actually being written. A nil
// recorder is allowed and answers false, so callers need no guard.
func (r *recorder) Available() bool { return r != nil && r.kg != nil }

func (r *recorder) SessionStarted(id string, meta map[string]interface{}) {
	if !r.Available() {
		return
	}
	if err := r.kg.StartSession(id, knowledgeUser(), meta); err != nil {
		log.Printf("knowledge: could not record the start of session %s: %v", id, err)
	}
}

func (r *recorder) SessionEnded(id string) {
	if !r.Available() {
		return
	}
	// An unknown id is an error from the graph, and it is logged rather than
	// propagated: failing to write history must never fail the request that
	// ends a session on the machine.
	if err := r.kg.EndSession(id); err != nil {
		log.Printf("knowledge: could not record the end of session %s: %v", id, err)
	}
}

func (r *recorder) Event(category, name string, data map[string]interface{}) {
	if !r.Available() {
		return
	}
	if err := r.kg.AddEvent(category, name, data); err != nil {
		log.Printf("knowledge: could not record %s/%s: %v", category, name, err)
	}
}

// Stats satisfies api.RecorderStats so the endpoint can report how much is
// stored. A recorder with no graph is never handed to the API, so this is
// only reached when there is one.
func (r *recorder) Stats() (nodes, events int) {
	if !r.Available() {
		return 0, 0
	}
	st := r.kg.GetStats()
	return st.NodeCount, st.EventCount
}

func (r *recorder) Close() {
	if !r.Available() {
		return
	}
	if err := r.kg.Close(); err != nil {
		log.Printf("knowledge: closing the database: %v", err)
	}
}

// knowledgeDBPath is where the graph lives. VACUUM_DB overrides it; empty
// disables persistence outright.
func knowledgeDBPath() string {
	if p, set := os.LookupEnv("VACUUM_DB"); set {
		return p
	}
	return "data/vacuum.db"
}

// knowledgeUser is the owner every session hangs off. This is a single-user
// device, so the id is a constant rather than an account system.
func knowledgeUser() string { return "owner" }
