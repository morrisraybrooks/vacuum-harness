package game

import (
	"sync"
	"testing"
	"time"
)

// THE REFRACTORY TIMER WROTE WITHOUT THE LOCK.
//
// endCurrentCycle finished with:
//
//	go func() {
//		time.Sleep(10 * time.Second)
//		a.currentCycle = nil
//	}()
//
// a.currentCycle is read under a.mu in seven places and written under it
// everywhere else. This one bare goroutine wrote it with no lock at all,
// and because one is spawned per cycle end, several overlap — the race
// detector caught two of them writing the same word.
func TestTheRefractoryTimerTakesTheLock(t *testing.T) {
	a := NewArousalAnalyst()
	a.refractoryPeriod = 5 * time.Millisecond

	var wg sync.WaitGroup
	// Several cycles ending close together, each arming its own timer,
	// while readers hammer the same field.
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a.mu.Lock()
			a.startNewCycle(ArousalDetection{Normalized: 0.5})
			a.endCurrentCycle(ArousalDetection{Normalized: 0.5}, false)
			a.mu.Unlock()
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				a.mu.RLock()
				_ = a.currentCycle
				a.mu.RUnlock()
			}
		}()
	}
	wg.Wait()
	time.Sleep(60 * time.Millisecond) // let every timer fire
}

// AND IT MUST NOT CLEAR A CYCLE IT DOES NOT OWN.
//
// The timer unconditionally nils currentCycle ten seconds later. If a new
// cycle began in the meantime — which is the whole point of the refractory
// ending — the timer destroys the live cycle instead of the finished one.
func TestTheRefractoryTimerDoesNotClearANewerCycle(t *testing.T) {
	a := NewArousalAnalyst()
	a.refractoryPeriod = 20 * time.Millisecond

	a.mu.Lock()
	a.startNewCycle(ArousalDetection{Normalized: 0.5})
	a.endCurrentCycle(ArousalDetection{Normalized: 0.5}, false)
	a.mu.Unlock()

	// A fresh cycle starts before the old one's timer fires.
	a.mu.Lock()
	a.startNewCycle(ArousalDetection{Normalized: 0.7})
	fresh := a.currentCycle
	a.mu.Unlock()

	if fresh == nil {
		t.Fatal("precondition: a new cycle should be live")
	}

	time.Sleep(60 * time.Millisecond) // the old cycle's timer fires in here

	a.mu.RLock()
	got := a.currentCycle
	a.mu.RUnlock()

	if got == nil {
		t.Error("the previous cycle's refractory timer cleared the live cycle that replaced it")
	} else if got != fresh {
		t.Errorf("the live cycle was replaced: got %p, want %p", got, fresh)
	}
}
