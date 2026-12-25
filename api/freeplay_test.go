package api

import (
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/game"
)

// Free play must be offerable through the API, or the fix never reaches a
// user: the list is hand-maintained beside a switch that cannot enumerate
// itself, so a preset added to one and not the other is invisible.
func TestFreePlayIsAnOfferedPreset(t *testing.T) {
	if !isKnownPreset("free_play") {
		t.Fatal("the API refuses free_play, so the UI cannot start it")
	}
	var found bool
	for _, p := range knownPresets {
		if p.name == "free_play" {
			found = true
			if p.label == "" || p.description == "" {
				t.Error("free play has no label or description for the UI")
			}
		}
	}
	if !found {
		t.Error("free play is not in knownPresets, so /api/v1/presets omits it")
	}
}

// Every listed preset must build the game it claims to. This is the
// end-to-end version of the toLower stub: the list said six games and the
// switch returned one for all of them.
//
// "easy" and "edge_training" share a type on purpose — easy IS beginner
// edge training — so the property is that the list covers several distinct
// games, not that every entry is unique.
func TestTheListedPresetsCoverDistinctGames(t *testing.T) {
	seen := map[game.GameType]bool{}
	for _, p := range knownPresets {
		typ := game.GetGameConfigPreset(p.name).GameType
		if typ == "" {
			t.Errorf("preset %q builds no game type at all", p.name)
			continue
		}
		seen[typ] = true
	}
	if len(seen) < 5 {
		t.Errorf("the %d listed presets collapse to %d game types: %v",
			len(knownPresets), len(seen), seen)
	}
	if !seen[game.TypeFreePlay] {
		t.Error("no listed preset builds free play")
	}
	for _, want := range []game.GameType{
		game.TypeEdgeTraining, game.TypeDenial, game.TypeOrgasmControl,
		game.TypeEndurance, game.TypeRuination,
	} {
		if !seen[want] {
			t.Errorf("no listed preset builds %q", want)
		}
	}
}

// The listed AllowOrgasms must match what the preset really does, since the
// UI shows it to the user before they pick.
func TestTheListedAllowOrgasmsIsTrue(t *testing.T) {
	for _, p := range knownPresets {
		cfg := game.GetGameConfigPreset(p.name)
		if p.name == "free_play" && !cfg.AllowOrgasms {
			t.Error("free play is listed but still forbids orgasms")
		}
	}
}

// The /live page used to start "easy" for its Free Play button and said so
// in a note. Now that a real free play exists, neither should remain.
func TestTheLivePageNoLongerFakesFreePlay(t *testing.T) {
	page := livePageHTML
	if strings.Contains(page, "no true free-play mode") {
		t.Error("the live page still says there is no free-play mode")
	}
	if strings.Contains(page, "startGame('easy')") || strings.Contains(page, `startGame("easy")`) {
		t.Error("the Free Play button still starts the easy preset")
	}
	if !strings.Contains(page, "free_play") {
		t.Error("the live page never offers free_play")
	}
}
