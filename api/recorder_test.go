package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// THE SERVER RAN EVERY SESSION AND REMEMBERED NONE OF THEM.
//
// knowledge/graph.go — a SQLite store with sessions, events and edges — had
// exactly one caller in the whole repo: the abandoned root main.go, which
// registers no real agents. cmd/server registers all eight and serves this
// whole surface, and everything it did vanished on exit.
//
// The recorder is an interface here, as SealMonitor is, so this package
// never takes on SQLite or cgo: the command that owns the database injects
// something that satisfies it.

type fakeRecorder struct {
	started []string
	ended   []string
	meta    []map[string]interface{}
}

func (f *fakeRecorder) SessionStarted(id string, meta map[string]interface{}) {
	f.started = append(f.started, id)
	f.meta = append(f.meta, meta)
}
func (f *fakeRecorder) SessionEnded(id string) { f.ended = append(f.ended, id) }

func TestStartingASessionIsRecorded(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	rec := &fakeRecorder{}
	s.SetRecorder(rec)

	id := createSession(t, s, validCreateBody)
	postTo(t, s, "/api/v1/session/"+id+"/start", "")

	if len(rec.started) != 1 || rec.started[0] != id {
		t.Fatalf("session starts recorded: %v, want [%s]", rec.started, id)
	}
}

func TestEndingASessionIsRecorded(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	rec := &fakeRecorder{}
	s.SetRecorder(rec)

	id := createSession(t, s, validCreateBody)
	postTo(t, s, "/api/v1/session/"+id+"/start", "")
	postTo(t, s, "/api/v1/session/"+id+"/end", `{"outcome":"victory"}`)

	if len(rec.ended) != 1 || rec.ended[0] != id {
		t.Fatalf("session ends recorded: %v, want [%s]", rec.ended, id)
	}
}

// A SESSION THAT NEVER STARTED IS NEVER RECORDED AS HAVING STARTED. The call
// belongs after the engine accepted it, so a refused start leaves no trace
// of a run that did not happen.
func TestARefusedStartIsNotRecorded(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	rec := &fakeRecorder{}
	s.SetRecorder(rec)

	postTo(t, s, "/api/v1/session/no-such-session/start", "")

	if len(rec.started) != 0 {
		t.Errorf("a start that was refused was recorded anyway: %v", rec.started)
	}
}

// WITH NO RECORDER THE SERVER IS UNCHANGED, so persistence is optional and
// a build that cannot open a database still serves.
func TestTheServerWorksWithNoRecorder(t *testing.T) {
	s := newTestServerWithGameDirector(t)

	id := createSession(t, s, validCreateBody)
	code := postTo(t, s, "/api/v1/session/"+id+"/start", "")

	if code >= 500 {
		t.Errorf("starting a session with no recorder returned %d", code)
	}
}

func postTo(t *testing.T, s *Server, path, body string) int {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(http.MethodPost, path, nil)
	} else {
		r = httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://"+r.Host)
	w := httptest.NewRecorder()
	s.routes().ServeHTTP(w, r)
	return w.Code
}

// THE OLD SERVER'S LAST ENDPOINT. Root main.go served GET /api/knowledge and
// nothing here replaced it, so the one store in the repo could not be read
// at all once that entry point stopped being run.
func TestKnowledgeIsReadable(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	s.SetRecorder(&fakeStatRecorder{nodes: 3, events: 11})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/knowledge", nil)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/knowledge returned %d: %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "11") || !strings.Contains(body, "\"recording\":true") {
		t.Errorf("the response does not report what is stored: %s", body)
	}
}

// AND IT SAYS SO WHEN NOTHING IS BEING RECORDED, rather than returning an
// empty set that reads like an empty database. This is the cgo case: a Pi
// binary built with CGO_ENABLED=0 serves fine and persists nothing, and the
// only way to notice is to be told.
func TestKnowledgeSaysWhenItIsNotRecording(t *testing.T) {
	s := newTestServerWithGameDirector(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/knowledge", nil)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("returned %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "\"recording\":false") {
		t.Errorf("a server with no memory did not say so: %s", rec.Body)
	}
}

type fakeStatRecorder struct {
	fakeRecorder
	nodes, events int
}

func (f *fakeStatRecorder) Stats() (nodes, events int) { return f.nodes, f.events }

// THE LAST THING THE OLD ENTRY POINT COULD DO THAT THIS ONE COULD NOT.
//
// Root main.go served GET /api/messagebus — a raw dump of bus counters.
// cmd/server builds a SystemMonitor that collects the same counters and
// more (agent liveness, host vitals) and flags dropped messages as
// problems, but nothing exposed it over HTTP, so the richer thing was
// unreachable while the poorer thing was the only one you could read.
func TestSystemHealthIsReadable(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	s.SetSystemHealth(func() any {
		return map[string]any{
			"ok":       false,
			"problems": []string{"the message bus has dropped 4 messages"},
			"bus":      map[string]any{"available": true, "messagesDropped": 4},
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/system", nil)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/system returned %d: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "messagesDropped") {
		t.Errorf("bus counters are not reported: %s", rec.Body)
	}
}

// AND IT SAYS SO WHEN NO MONITOR IS WIRED, rather than reporting a healthy
// system it never asked about. "ok": true from a server with no monitor is
// the same class of lie as an empty database reading as empty.
func TestSystemHealthSaysWhenNothingIsWatching(t *testing.T) {
	s := newTestServerWithGameDirector(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/system", nil)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("returned %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "\"monitored\":false") {
		t.Errorf("a server with no monitor did not say so: %s", rec.Body)
	}
}
