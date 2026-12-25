package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/harness"
)

// THE CATALOG IS BUILT FROM THE CONSTANTS, NEVER TYPED OUT.
//
// A sidebar is where a number goes stale: somebody edits modes.go and the
// label in the rail keeps saying 55 for a year. Every figure the picker shows
// comes from ProfileFor, so the two cannot drift.
func TestThePatternCatalogCoversEveryMode(t *testing.T) {
	got := patternCatalog()
	if len(got) != len(harness.AllModes()) {
		t.Fatalf("catalog has %d entries for %d modes", len(got), len(harness.AllModes()))
	}
	for i, m := range harness.AllModes() {
		if got[i].Key != string(m) {
			t.Errorf("entry %d is %q, want %q; the catalog must follow AllModes order", i, got[i].Key, m)
		}
		if got[i].Title == "" || got[i].Detail == "" {
			t.Errorf("%s has an empty title or detail; the picker would show a blank row", m)
		}
	}
}

// EVERY ROW SAYS WHICH CHAMBER IT DRIVES, because two of the five are not the
// insert and a picker that hides that invites aiming one at the wrong place.
func TestEveryPatternRowNamesItsChamber(t *testing.T) {
	for _, p := range patternCatalog() {
		if p.Zone != string(harness.ZoneInsert) && p.Zone != string(harness.ZoneShell) {
			t.Errorf("%s reports chamber %q, which is neither", p.Key, p.Zone)
		}
		prof, err := harness.ProfileFor(harness.Mode(p.Key))
		if err != nil {
			t.Fatalf("ProfileFor(%q): %v", p.Key, err)
		}
		if p.Zone != string(prof.Zone) {
			t.Errorf("%s says chamber %q but its profile drives %q", p.Key, p.Zone, prof.Zone)
		}
	}
}

// A CYCLING PATTERN MUST NOT BE DESCRIBED AS A SINGLE PRESSURE. The whole
// finding behind the engorge rework is that the shape matters more than the
// number; a row reading "50 mmHg" for a hold-release cycle teaches the wrong
// thing before the session starts.
func TestACyclingPatternIsDescribedAsACycle(t *testing.T) {
	for _, p := range patternCatalog() {
		prof, err := harness.ProfileFor(harness.Mode(p.Key))
		if err != nil {
			t.Fatalf("ProfileFor: %v", err)
		}
		if prof.Cycles == 0 {
			continue
		}
		if !strings.Contains(strings.ToLower(p.Detail), "cycle") {
			t.Errorf("%s is a %d-cycle pattern but its detail %q never says so", p.Key, prof.Cycles, p.Detail)
		}
		if !strings.Contains(p.Detail, fmt.Sprintf("%.0f", prof.FirstPeak)) {
			t.Errorf("%s detail %q omits its opening peak %.0f; the row should show it starts low", p.Key, p.Detail, prof.FirstPeak)
		}
	}
}

func TestThePatternsEndpointServesTheCatalog(t *testing.T) {
	rec := httptest.NewRecorder()
	handlePatterns(rec, httptest.NewRequest(http.MethodGet, "/api/patterns", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	var body struct {
		Patterns []patternRow `json:"patterns"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Patterns) != len(harness.AllModes()) {
		t.Fatalf("served %d patterns, want %d", len(body.Patterns), len(harness.AllModes()))
	}
}

// THE ENDPOINT IS THE VALIDATION BOUNDARY. A pattern click must not be able
// to name a mode that does not exist: the UI is the least trustworthy part of
// this program and the one a stale cached page lives in.
func TestAPatternRequestRefusesAnUnknownMode(t *testing.T) {
	for _, bad := range []string{"", "throb", "engorge_everything", "../../etc/passwd"} {
		if _, err := validatePattern(bad); err == nil {
			t.Errorf("validatePattern(%q) was accepted", bad)
		}
	}
}

// AND A STALE PAGE SAYING "engorge" GETS TOLD THE WORD SPLIT, rather than
// being told it was never a mode. A page cached before 2026-12-25 says
// exactly this.
func TestAPatternRequestRefusesTheBareEngorgeAndSaysWhichToPick(t *testing.T) {
	_, err := validatePattern("engorge")
	if err == nil {
		t.Fatal("validatePattern(\"engorge\") was accepted; it names no chamber")
	}
	if !strings.Contains(err.Error(), "which chamber") {
		t.Errorf("the refusal %q does not tell a stale page that the word split", err.Error())
	}
}

func TestEveryRealModeIsAccepted(t *testing.T) {
	for _, m := range harness.AllModes() {
		if _, err := validatePattern(string(m)); err != nil {
			t.Errorf("validatePattern(%q) refused a real mode: %v", m, err)
		}
	}
}

// THE HANDLER MUST REFUSE BEFORE IT REACHES THE SESSION.
//
// The manager here carries a nil LLM client deliberately, following
// TestNewRejectsAMalformedBody: if a bad pattern ever gets past validation
// and into mgr.Send, the test does not quietly pass — it fails on the nil
// client instead of returning the 400 these assertions want.
func TestThePatternHandlerRefusesBadInputBeforeTouchingTheSession(t *testing.T) {
	mgr := harness.NewManager(nil, nil, "")
	h := handlePattern(mgr)

	for _, tc := range []struct {
		name, body string
	}{
		{"truncated json", `{"session_id":"x","pattern":`},
		{"wrong type", `{"session_id":"x","pattern":7}`},
		{"not json", `nonsense`},
		{"no session id", `{"pattern":"hold"}`},
		{"no pattern", `{"session_id":"x"}`},
		{"unknown pattern", `{"session_id":"x","pattern":"throb"}`},
		{"path traversal", `{"session_id":"x","pattern":"../../etc/passwd"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h(rec, httptest.NewRequest(http.MethodPost, "/api/chat/pattern", strings.NewReader(tc.body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
			}
		})
	}
}

// A STALE PAGE ASKING FOR "engorge" IS TOLD WHICH HALF TO PICK, through the
// HTTP response and not just in the Go error. A page cached before the split
// is the realistic caller here.
func TestThePatternHandlerPassesTheEngorgeSplitThrough(t *testing.T) {
	mgr := harness.NewManager(nil, nil, "")
	rec := httptest.NewRecorder()
	handlePattern(mgr)(rec, httptest.NewRequest(http.MethodPost, "/api/chat/pattern",
		strings.NewReader(`{"session_id":"x","pattern":"engorge"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "which chamber") {
		t.Errorf("response %s does not tell the page the word split", rec.Body.String())
	}
}

// A GET IS NOT A WAY TO DRIVE THE MACHINE. A pattern click changes a live
// session's plan, so it is a POST and nothing else.
func TestThePatternHandlerIsPostOnly(t *testing.T) {
	mgr := harness.NewManager(nil, nil, "")
	rec := httptest.NewRecorder()
	handlePattern(mgr)(rec, httptest.NewRequest(http.MethodGet, "/api/chat/pattern", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", rec.Code)
	}
}

// A VALID PATTERN FOR A SESSION THAT DOES NOT EXIST IS A 404, not a 400 and
// not a crash. The page can hold a session id that has since ended.
func TestAValidPatternForAMissingSessionIsNotFound(t *testing.T) {
	mgr := harness.NewManager(nil, nil, "")
	rec := httptest.NewRecorder()
	handlePattern(mgr)(rec, httptest.NewRequest(http.MethodPost, "/api/chat/pattern",
		strings.NewReader(`{"session_id":"nosuch","pattern":"hold"}`)))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body = %s", rec.Code, rec.Body.String())
	}
}

// PRE-SESSION, A PATTERN IS ENOUGH TO START, the same way a game alone is.
// Morris asked for tabs switchable at any time, which only makes sense if the
// Patterns tab does something before a session exists.
func TestAPatternAloneIsRefusedWhenItIsNotAPattern(t *testing.T) {
	mgr := harness.NewManager(nil, nil, "")
	rec := httptest.NewRecorder()
	handleNew(mgr, nil)(rec, httptest.NewRequest(http.MethodPost, "/api/chat/new",
		strings.NewReader(`{"pattern":"throb"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

// THE PLANNER IS TOLD WHAT THE PRESET MEANS IN NUMBERS, not just its name.
// Decision 1 routes a preset through the Planner, and the Planner cannot fit
// a preset to a game's cap if all it receives is the word "pulse".
func TestThePlannerAskCarriesTheProfileNumbers(t *testing.T) {
	for _, m := range harness.AllModes() {
		ask := patternAsk(m)
		p, err := harness.ProfileFor(m)
		if err != nil {
			t.Fatalf("ProfileFor: %v", err)
		}
		if !strings.Contains(ask, string(m)) {
			t.Errorf("the ask for %s never names the mode: %q", m, ask)
		}
		if !strings.Contains(ask, string(p.Zone)) {
			t.Errorf("the ask for %s never names its chamber %q: %q", m, p.Zone, ask)
		}
		if !strings.Contains(ask, patternDetail(p)) {
			t.Errorf("the ask for %s omits its numbers %q: %q", m, patternDetail(p), ask)
		}
	}
}

// THE PAGE MUST ACTUALLY WIRE THE TABS.
//
// Everything above tests Go. The tab bar is HTML and JavaScript inside a Go
// string, where nothing type-checks and a rename is silent: the pattern list
// can stop loading, or a click can stop reaching the endpoint, and every Go
// test here still passes. This reads the page's own source, following the
// tripwires already in this repo, and fails if the wiring goes missing.
func TestThePageWiresBothTabsAndThePatternEndpoint(t *testing.T) {
	for _, want := range []string{
		`id="tab-game"`, `id="tab-pat"`, // the two tabs exist
		`id="pane-game"`, `id="pane-pat"`, // and their panes
		`id="patterns"`,                // the list container
		`loadPatterns()`,               // it is populated at boot
		`'/api/patterns'`,              // from the catalog endpoint
		`'/api/chat/pattern'`,          // and a click reaches the session
		`$('#tab-pat').onclick`,        // the tab is actually clickable
		`$('#tab-game').onclick`,       //
		`pattern:selectedPattern`,      // a pre-session pick is sent to start
		`role="tablist"`, `role="tab"`, // and it is reachable without a mouse
	} {
		if !strings.Contains(indexHTML, want) {
			t.Errorf("the page no longer contains %q; the Patterns tab is not wired", want)
		}
	}
}

// THE PATTERN LIST MUST NOT CARRY ITS OWN NUMBERS.
//
// The whole point of serving the catalog is that pressures live in modes.go
// and nowhere else. A well-meaning edit that hardcodes "35 mmHg" into the
// page for speed re-creates the drift this design exists to prevent, and no
// other test would notice.
func TestThePageDoesNotHardcodePatternPressures(t *testing.T) {
	start := strings.Index(indexHTML, "async function loadPatterns")
	if start < 0 {
		t.Fatal("loadPatterns is gone from the page")
	}
	end := strings.Index(indexHTML[start:], "async function applyPattern")
	if end < 0 {
		t.Fatal("applyPattern is gone from the page")
	}
	body := indexHTML[start : start+end]
	if strings.Contains(body, "mmHg") {
		t.Error("loadPatterns writes \"mmHg\" itself; every figure must come from p.detail, server-rendered from the profile constants")
	}
	for _, n := range []string{"35", "50", "70", "20"} {
		if strings.Contains(body, n) {
			t.Errorf("loadPatterns contains the literal %q; pattern numbers belong in modes.go, not in the page", n)
		}
	}
}

// A SESSION WITH NO GAME MUST NOT RENDER AS A GAME.
//
// Found by running the page, not by reading it. j.game.key is "" when no game
// was picked, and "" !== 'free' is true, so the opening label took the game
// branch and drew a bare controller emoji with an empty title — on every
// goal-only session, not just on the pattern path this work added. The two
// other game checks in the page already guarded the key; the label did not.
func TestTheOpeningLabelGuardsAnEmptyGameKey(t *testing.T) {
	n := strings.Count(indexHTML, "key!=='free'")
	guarded := strings.Count(indexHTML, "key && j.game.key!=='free'") +
		strings.Count(indexHTML, "game.key && game.key!=='free'")
	if guarded != n {
		t.Errorf("%d of %d 'key!==free' checks also test that the key is non-empty; an unguarded one renders a game badge for a session with no game", guarded, n)
	}
}

// A PATTERN CLICK MUST LEAVE A MARK IN THE TRANSCRIPT. It replans a live
// session; a plan that changes with nothing in the record saying why is
// unreadable afterwards, in the chat and in the history page.
func TestAPatternClickIsRecordedInTheTranscript(t *testing.T) {
	start := strings.Index(indexHTML, "async function applyPattern")
	if start < 0 {
		t.Fatal("applyPattern is gone from the page")
	}
	body := indexHTML[start : start+1200]
	if !strings.Contains(body, "addTurn({role:'user'") {
		t.Error("applyPattern does not add a user turn; the replan would appear with no stated cause")
	}
}

// THE PRESET MUST BE RECORDED ON THE SESSION, not only phrased at the
// Planner. The Operator's prompt carries the playbook off the session, so a
// preset that reached only the Planner left the agent that chooses actions
// with nothing to act on — which is how a 45-second hold became wait 2s.
func TestStartingWithAPatternRecordsItOnTheSession(t *testing.T) {
	src := readChatSource(t, "main.go")
	if !strings.Contains(src, "SetActivePattern(startPattern)") {
		t.Error("handleNew does not record the opening preset on the session")
	}
	ps := readChatSource(t, "patterns.go")
	if !strings.Contains(ps, "sess.SetActivePattern(m)") {
		t.Error("handlePattern does not record the preset on the session")
	}
	// Order matters: recording it after the ask would leave the very turn
	// that starts the preset running without its playbook.
	set := strings.Index(ps, "sess.SetActivePattern(m)")
	ask := strings.Index(ps, "patternAsk(m)")
	if set < 0 || ask < 0 || set > ask {
		t.Error("the preset is recorded after the ask; the turn that starts it would not carry the playbook")
	}
}

func readChatSource(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

// THE TURN BUDGET HAS ONE SOURCE. The playbook tells the Operator to fit one
// round inside a turn; if the handler's timeout drifts from the constant the
// playbook reasons about, that advice silently becomes wrong and the waits
// get dropped again.
func TestTheHandlersUseTheSharedTurnBudget(t *testing.T) {
	for _, f := range []string{"main.go", "patterns.go"} {
		src := readChatSource(t, f)
		if strings.Contains(src, "100*time.Second") {
			t.Errorf("%s hardcodes a 100s turn timeout instead of harness.TurnBudgetSeconds", f)
		}
	}
	if !strings.Contains(readChatSource(t, "patterns.go"), "harness.TurnBudgetSeconds") {
		t.Error("patterns.go does not use the shared turn budget")
	}
}
