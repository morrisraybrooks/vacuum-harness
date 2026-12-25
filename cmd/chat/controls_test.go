package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/harness"
)

// THE CONSOLE COULD NOT STOP THE MACHINE EXCEPT BY TYPING.
//
// The dashboard cmd/server serves has START, PAUSE and END buttons, a live
// intensity scale and a safety panel. The chat console — the page this
// machine is actually played on — had "Start session" and "Send". Halting
// meant typing the word "stop" into the chat box, mid-session, by someone
// with low vision who is not in a state to type carefully, and waiting for
// a model round trip to notice it.
//
// A button does not wait for a model.

func newCtlSession(t *testing.T) (*harness.Manager, *harness.Session) {
	t.Helper()
	mgr := harness.NewManager(nil, func() harness.Executor { return harness.NewLogExecutor(50) }, "")
	s := mgr.CreateGame("play", "free")
	return mgr, s
}

func ctlPost(t *testing.T, h http.HandlerFunc, body string) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	w := httptest.NewRecorder()
	h(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestTheStopButtonEndsTheSession(t *testing.T) {
	mgr, s := newCtlSession(t)

	code, _ := ctlPost(t, handleStop(mgr, nil), `{"session_id":"`+s.ID+`"}`)
	if code != http.StatusOK {
		t.Fatalf("stop returned %d", code)
	}
	if !s.Done() {
		t.Error("the session is still running after STOP")
	}
}

// STOP DOES NOT WAIT FOR THE MODEL. It acts on the session directly, so it
// works while a turn is in flight and while the LLM is unreachable.
func TestStopNeedsNoModel(t *testing.T) {
	mgr, s := newCtlSession(t)
	// No LLM client is configured on this manager at all.
	ctlPost(t, handleStop(mgr, nil), `{"session_id":"`+s.ID+`"}`)

	if !s.Done() {
		t.Error("STOP depended on the model being reachable")
	}
}

func TestThePauseButtonPausesAndResumes(t *testing.T) {
	mgr, s := newCtlSession(t)

	if code, _ := ctlPost(t, handlePause(mgr), `{"session_id":"`+s.ID+`","paused":true}`); code != http.StatusOK {
		t.Fatalf("pause returned %d", code)
	}
	if !s.Paused() {
		t.Fatal("the session is not paused")
	}

	ctlPost(t, handlePause(mgr), `{"session_id":"`+s.ID+`","paused":false}`)
	if s.Paused() {
		t.Error("the session is still paused after resume")
	}
}

// THE CONSOLE CAN SEE WHAT THE MACHINE IS DOING. There was no way at all to
// read the level: the page showed prose and action chips scrolling past.
func TestStatusReportsWhatTheMachineIsDoing(t *testing.T) {
	mgr, s := newCtlSession(t)

	r := httptest.NewRequest(http.MethodGet, "/api/chat/status?session_id="+s.ID, nil)
	w := httptest.NewRecorder()
	handleStatus(mgr)(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status returned %d: %s", w.Code, w.Body)
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("status is not JSON: %v", err)
	}
	for _, k := range []string{"level", "cap", "paused", "done", "live", "orgasms", "edges"} {
		if _, ok := out[k]; !ok {
			t.Errorf("status does not report %q: %v", k, out)
		}
	}
}

// AN UNKNOWN SESSION IS AN HONEST 404, never a zeroed status that reads
// like a machine sitting safely at rest.
func TestStatusForAnUnknownSessionIsNotAZeroedReading(t *testing.T) {
	mgr, _ := newCtlSession(t)

	r := httptest.NewRequest(http.MethodGet, "/api/chat/status?session_id=nope", nil)
	w := httptest.NewRecorder()
	handleStatus(mgr)(w, r)

	if w.Code == http.StatusOK {
		t.Errorf("an unknown session reported OK with a status body: %s", w.Body)
	}
}
