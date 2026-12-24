// Package integration exercises agents the way the server wires them: several
// agents on one message bus, talking to each other.
//
// Everything here goes through the real bus. Nothing is stubbed but the TTS
// sink, which captures what the machine would say out loud.
package integration

import (
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/dialogue"
	"github.com/morris/vacuum-agents/game"
	"github.com/morris/vacuum-agents/harness"
)

// rig is a dialogue agent and a game director on one bus, as cmd/server
// builds them.
type rig struct {
	bus    *core.MessageBus
	speech *dialogue.DialogueAgent
	games  *game.GameDirector
	spoken chan string
}

func newRig(t *testing.T) *rig {
	t.Helper()

	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	t.Cleanup(bus.Stop)

	speech := dialogue.NewDialogueAgent()
	games := game.NewGameDirector()

	spoken := make(chan string, 64)

	for _, a := range []core.Agent{speech, games} {
		a.SetMessageBus(bus)
		if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
			t.Fatalf("Initialize %s: %v", a.GetID(), err)
		}
		if err := a.Start(); err != nil {
			t.Fatalf("Start %s: %v", a.GetID(), err)
		}
		agent := a
		t.Cleanup(func() { _ = agent.Stop() })
	}

	speech.SetTTSCallbacks(
		func(text string, _ string, _, _, _ float64) bool {
			select {
			case spoken <- text:
			default:
			}
			return true
		},
		nil, nil, nil, nil,
	)
	// There is a SetDialogueConfig but no getter, so start from the default.
	cfg := dialogue.DefaultDialogueConfig()
	cfg.QueueUtterances = false
	cfg.EnableTTS = true
	speech.SetDialogueConfig(cfg)

	return &rig{bus: bus, speech: speech, games: games, spoken: spoken}
}

// nextLine waits for the machine to say something.
func (r *rig) nextLine(t *testing.T, within time.Duration, what string) string {
	t.Helper()
	select {
	case line := <-r.spoken:
		return line
	case <-time.After(within):
		t.Fatalf("the machine said nothing when %s", what)
		return ""
	}
}

// Free play is the catalog's open mode: no win, no lose, no edge target. The
// dialogue agent should still narrate the session starting.
func TestFreePlaySessionSpeaks(t *testing.T) {
	free, ok := harness.GameByKey("free")
	if !ok {
		t.Fatal("the catalog has no free play")
	}
	if free.TargetEdges != 0 || free.OrgasmLoses {
		t.Fatalf("free play is supposed to have no win or lose conditions, got %+v", free)
	}

	r := newRig(t)

	s, err := r.games.CreateGame(game.GetGameConfigPreset("easy"))
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	if err := r.games.StartGame(s.ID); err != nil {
		t.Fatalf("StartGame: %v", err)
	}

	line := r.nextLine(t, 3*time.Second, "a free play session started")
	t.Logf("on start the machine said: %q", line)
}

// The first game in the catalog after free play. This is the whole arc: the
// game starts, the player edges, and the machine reacts to each.
func TestEdgeTrainingNarratesTheSession(t *testing.T) {
	first, ok := harness.GameByKey("edge_training")
	if !ok {
		t.Fatal("the catalog has no edge_training")
	}
	if first.TargetEdges == 0 {
		t.Fatal("edge training is supposed to be edge-counted")
	}

	r := newRig(t)

	s, err := r.games.CreateGame(game.GetGameConfigPreset("edge_training"))
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	if err := r.games.StartGame(s.ID); err != nil {
		t.Fatalf("StartGame: %v", err)
	}

	start := r.nextLine(t, 3*time.Second, "edge training started")
	t.Logf("on start: %q", start)

	// The player edges. The arousal analyst broadcasts this in the running
	// system; here the bus carries the same message.
	for n := 1; n <= 3; n++ {
		msg := core.NewAgentMessage(core.MessageEdgeDetected, "test").
			WithPayload(map[string]interface{}{
				"edgeNumber": n,
				"intensity":  0.6,
			})
		if err := r.bus.Broadcast(msg); err != nil {
			t.Fatalf("broadcasting edge %d: %v", n, err)
		}

		line := r.nextLine(t, 3*time.Second, "an edge was detected")
		t.Logf("on edge %d: %q", n, line)
	}
}
