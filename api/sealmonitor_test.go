package api

import (
	"sync"
	"testing"
)

// fakeSeal records the lifecycle calls the session makes.
type fakeSeal struct {
	mu      sync.Mutex
	started int
	stopped int
	paused  int
	resumed int
}

func (f *fakeSeal) Start() error {
	f.mu.Lock()
	f.started++
	f.mu.Unlock()
	return nil
}

func (f *fakeSeal) Stop() error {
	f.mu.Lock()
	f.stopped++
	f.mu.Unlock()
	return nil
}

func (f *fakeSeal) Pause() {
	f.mu.Lock()
	f.paused++
	f.mu.Unlock()
}

func (f *fakeSeal) Resume() {
	f.mu.Lock()
	f.resumed++
	f.mu.Unlock()
}

func (f *fakeSeal) counts() (started, stopped, paused, resumed int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.started, f.stopped, f.paused, f.resumed
}

// The seal monitor runs WITH THE SESSION, not with the server.
//
// At rest, with no cup attached, the AVL reads about atmosphere - and the
// monitor reads atmosphere as a failing seal. Starting it at boot would have
// it close the vent and run the pump on an empty machine, so it starts when a
// session starts and stops when the session ends.
func TestTheSealMonitorFollowsTheSession(t *testing.T) {
	s := NewServer(8099)
	seal := &fakeSeal{}
	s.SetSealMonitor(seal)

	s.setSessionActive(true)
	if started, _, _, _ := seal.counts(); started != 1 {
		t.Errorf("a session start started the seal monitor %d times, want 1", started)
	}

	s.setSessionActive(false)
	if _, stopped, _, _ := seal.counts(); stopped != 1 {
		t.Errorf("a session end stopped the seal monitor %d times, want 1", stopped)
	}
}

// A paused session is still a sealed one: the cup is still attached and the
// vacuum is still standing, so the monitor pauses rather than stopping.
func TestAPausedSessionPausesTheSealMonitor(t *testing.T) {
	s := NewServer(8099)
	seal := &fakeSeal{}
	s.SetSealMonitor(seal)

	s.pauseSealMonitor()
	s.resumeSealMonitor()

	_, stopped, paused, resumed := seal.counts()
	if paused != 1 || resumed != 1 {
		t.Errorf("pause/resume = %d/%d, want 1/1", paused, resumed)
	}
	if stopped != 0 {
		t.Error("a pause stopped the seal monitor; the cup is still attached")
	}
}

// No monitor wired is not a crash.
func TestTheSessionWorksWithNoSealMonitorWired(t *testing.T) {
	s := NewServer(8099)
	s.setSessionActive(true)
	s.pauseSealMonitor()
	s.resumeSealMonitor()
	s.setSessionActive(false)
}
