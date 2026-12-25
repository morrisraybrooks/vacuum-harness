package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/morris/vacuum-agents/llm"
)

// This file holds the two strategic agents that sit around the Operator
// (the chat agent in session.go). Together the three form the harness:
//
//   Planner  -> sets the arc for the next stretch of the session
//   Operator -> runs that arc: talks to the user and drives the machine
//   Monitor  -> reviews each turn and decides whether to continue, adapt,
//               re-plan, or stop
//
// Each agent is one LLM role with its own prompt. They run synchronously,
// once per user turn, in that order.

// Plan is the Planner's output: the strategic intent the Operator executes.
type Plan struct {
	Phase           string  `json:"phase"`            // e.g. warmup, tease, build, edge, climax, cooldown
	TargetIntensity float64 `json:"target_intensity"` // 0..1 ceiling for this phase
	ApproxSeconds   int     `json:"approx_seconds"`   // rough length of the phase
	Mood            string  `json:"mood"`             // how the Operator should sound
	Note            string  `json:"note"`             // one line of guidance

	// LimitIntensity is a hard ceiling the USER set during planning ("never
	// above 0.4"). Zero means they set none. It binds in code, not only in
	// the model's goodwill: see Session.cap. It is never raised by a
	// later turn — only the user lowering it, or a new session, changes it.
	LimitIntensity float64 `json:"limit_intensity"`
}

// Watch is the Monitor's verdict on the turn that just happened.
type Watch struct {
	Decision string `json:"decision"` // continue | adapt | replan | stop
	Reason   string `json:"reason"`
	Safeword bool   `json:"safeword"` // user asked to stop / used a safeword
	Outcome  string `json:"outcome"`  // "", "won", or "lost" when a game resolves
}

// plannerPhases is the planner's phase vocabulary, shared by the planner and
// the planning-stage prompt so the two can never drift apart.
//
// "climax" is here because without a terminal phase no arc could resolve:
// warmup, tease and build are ramps, cooldown is a retreat, and "edge" means
// approach and back off by definition. A session asked to finish had no word
// for finishing, so it stalled in "build" indefinitely.
const plannerPhases = "warmup|tease|build|edge|climax|cooldown"

// Planner is the strategic agent. It reads the goal and the story so far and
// decides the arc for the next stretch.
type Planner struct{ llm *llm.Client }

// NewPlanner builds a Planner over an LLM client.
func NewPlanner(c *llm.Client) *Planner { return &Planner{llm: c} }

// Plan produces the next Plan. prev may be the zero Plan at session start.
// plannerSystemPrompt builds the Planner's system prompt.
//
// It takes Progress because the planner used to be given the goal, the
// recent talk and the previous plan, and never the counts. With a goal of
// "two orgasms" and one already delivered it had no way to aim at the
// second — it could only re-read the goal and start from the top.
// Refreshing the arc is worth little if the arc cannot see where it is.
func plannerSystemPrompt(goal string, prev Plan, pr Progress) string {
	progressLine := "Nothing has happened yet; this is the start of the session."
	if pr.Orgasms > 0 || pr.Edges > 0 {
		progressLine = fmt.Sprintf(
			"So far this session the user has had %d orgasm(s) and been taken to %d edge(s). That is the counted record, not a guess — plan from it.",
			pr.Orgasms, pr.Edges)
	}

	return shellBriefing() + "\n\n" + fmt.Sprintf(`You are the PLANNER agent for an adult pleasure machine.
You do NOT talk to the user. You set the arc for the next stretch of the session.

User's goal: %s

%s

Reply with ONE JSON object and nothing else, in exactly this shape:
{"phase":"build","target_intensity":0.65,"approx_seconds":180,"mood":"how the operator should sound","note":"one line of tactical guidance","limit_intensity":0.0}

Those values are an EXAMPLE of the shape, not literals to copy. phase is exactly ONE of: `+plannerPhases+`. target_intensity and limit_intensity are each a single number between 0.0 and 1.0, and approx_seconds a single whole number between 30 and 600. Never answer with a range ("0.0-1.0") or with alternatives separated by "|" — those are not numbers and not values, and a reply containing them cannot be read.

Move the session forward sensibly from where it is. Raise target_intensity gradually across phases toward the goal; back off for cooldown. Keep it coherent with what has already happened.

"climax" is the phase that finishes. If the user's goal is to come and they have said they are ready, move to "climax" and stay there until it happens — never park the session in "build" or "edge" indefinitely. "edge" means approach and back off, so by itself it can never complete a goal. Withhold only when the game's rules tell you to.

If the goal names a NUMBER, compare it with the counted record above and act on which side of it you are on:

- COUNT BELOW THE NUMBER — the goal is NOT met, and this is the usual case. Plan the remainder, not a fresh start. If the user has said they are ready, that means phase "climax" at a target_intensity high enough to finish, held there until the count rises. Do not park in "build" or "edge", and do not wait to be asked twice.
- COUNT AT OR ABOVE THE NUMBER — the goal is met. Now move to "cooldown", drop target_intensity and stop driving for more. The number the user said is the number they consented to; another climax past it is not generosity.

Delivering is the default. The cooldown rule applies only when the count above actually says the number has been reached.

THE MACHINE MUST REST. It cannot draw continuously for more than 300 seconds. At that point the safety monitor STOPS THE SESSION, whatever your arc says — it does not negotiate and it does not care what you promised. Never hold a high intensity "until" something happens, and never plan an outcome that needs an unbroken run longer than that. Build pauses into the arc and let the level drop between them, or the session ends before the user gets where you were taking them.`, goal, progressLine)
}

func (p *Planner) Plan(ctx context.Context, goal string, history []Turn, prev Plan, pr Progress) (Plan, error) {
	sys := plannerSystemPrompt(goal, prev, pr)

	msgs := []llm.Message{{Role: llm.RoleSystem, Content: sys}}
	if prev.Phase != "" {
		b, _ := json.Marshal(prev)
		msgs = append(msgs, llm.Message{Role: llm.RoleUser, Content: "Previous plan:\n" + string(b)})
	}
	msgs = append(msgs, llm.Message{Role: llm.RoleUser, Content: "Recent conversation:\n" + transcript(history, 8)})

	raw, err := p.llm.Complete(ctx, llm.Request{Messages: msgs})
	if err != nil {
		return Plan{}, err
	}
	var plan Plan
	if obj := extractJSONObject(raw); obj != "" {
		_ = json.Unmarshal([]byte(obj), &plan)
	}
	if plan.Phase == "" {
		// Safe default so the session can still run if the model misfires.
		plan = Plan{Phase: "tease", TargetIntensity: 0.3, ApproxSeconds: 120, Mood: "slow and teasing", Note: "ease in"}
	}
	if plan.TargetIntensity < 0 {
		plan.TargetIntensity = 0
	}
	if plan.TargetIntensity > 1 {
		plan.TargetIntensity = 1
	}
	return plan, nil
}

// PlanTalk is the Planner's conversational output during the planning phase:
// what it says to the user, the plan it is proposing, and whether the user has
// agreed to begin.
type PlanTalk struct {
	Say   string `json:"say"`
	Plan  Plan   `json:"plan"`
	Ready bool   `json:"ready"`
}

// Converse runs the Planner as the voice of the planning phase. It talks WITH
// the user in character — proposing an arc, asking what they want, refining —
// and sets Ready true once the user agrees to begin. No hardware acts yet.
// planSay recovers the line to show the user from a planner reply.
//
// The fallback here used to be `pt.Say = strings.TrimSpace(raw)`, which on
// malformed JSON showed the user the WHOLE object as the machine's speech —
// schema placeholders included. In one live free-play session four turns of
// five came back as a raw blob beginning {"say":"Good girl, ...
//
// The model malforms it by copying the prompt's own schema style into its
// values: the schema prints "phase" as a pipe-separated enum and
// target_intensity as a range, and the model answers in kind with
// "target_intensity":0.0-1.00, which is not a number. The Operator path has
// salvageSay for exactly this; the planner simply never called it.
//
// Order: the say string if one can be found, then prose with no JSON in it
// at all, then a line that admits the stumble. Never the raw object.
func planSay(raw string) string {
	if say := salvageSay(raw); say != "" {
		return say
	}
	txt := strings.TrimSpace(raw)
	// Prose with no JSON object in it is just speech.
	if !strings.Contains(txt, "{") {
		return txt
	}
	return "(the machine stumbled over its words — say that again?)"
}

// plannerConversePrompt is the planning-stage voice: the Planner talking
// WITH the user before anything physical happens.
//
// EXTRACTED 2026-12-25 so a test can read it. The Operator's prompt is a
// method and the Monitor's is a function, but this one was built inline and
// was therefore the one prompt nothing could assert on. The returned string
// is unchanged apart from the shell briefing this task adds.
func plannerConversePrompt(persona, goal, gameLine string, ceiling float64) string {
	return shellBriefing() + "\n\n" + fmt.Sprintf(`%s

You are in the PLANNING STAGE. You are the voice right now — talk WITH the user, in character, to agree on how this session will go before anything starts. Nothing physical happens yet.

The user's goal: %s%s

Your job this stage:
- Propose an arc in your own voice and ask the user what they want: how intense, how fast, how long, what they are in the mood for, any limits or safeword.
- React to their answers and refine. Keep it short and hot — this is foreplay, not a form.
- If the user states the numbers outright (e.g. "0.8 for ten minutes"), take them as given, confirm them back in one line and set "ready": true - do not interrogate.
- THE MACHINE MUST REST. It cannot draw continuously for more than LIMITSEC
seconds; at that point the safety gate STOPS THE SESSION, whatever
your arc says. Never write a plan that holds a high intensity "until"
something happens, and never promise an outcome that needs an unbroken
run longer than that — build in pauses and let the level drop, or the
session ends before the user gets there.
- ASK AT MOST ONE ROUND OF QUESTIONS, and never ask again about something the user has already answered, in numbers OR in their own words. "about five minutes", "slow and mean", "as hard as I can take" are answers; turn them into numbers yourself and set "ready": true. A user who has told you what they want and given a safeword has told you enough to begin. If you are unsure, pick sensible values, say what you have chosen in one line, and begin - the arc is revised continuously once the session is running, so a cautious start costs a turn and an endless setup costs the whole session.
- When the user clearly signals they are ready to begin (e.g. "go", "start", "I'm ready", "do it", "yes", "let's go"), set "ready": true and give a final launching line.
- Keep every proposed intensity at or below %.2f.
- Keep it to one or two sentences a turn. This is foreplay, not a form.

Reply with ONE JSON object and nothing else, in exactly this shape:
{"say":"what you say to the user, in character","plan":{"phase":"tease","target_intensity":0.45,"approx_seconds":120,"mood":"how the operator should sound","note":"one line of tactical guidance for the operator","limit_intensity":0.0},"ready":false}

Those values are an EXAMPLE of the shape, not literals to copy. phase is exactly ONE of: `+plannerPhases+`. target_intensity is a single number between 0.0 and %.2f; limit_intensity a single number between 0.0 and 1.0; approx_seconds a single whole number between 30 and 600; ready is true or false. Never answer with a range ("0.0-1.00") or with alternatives separated by "|" — those are not numbers and not values, and a reply containing them cannot be read.

If the user states a hard ceiling of their own ("never above 0.4", "nothing past half"), put that number in limit_intensity and confirm it back to them. It is enforced in code and cannot be raised later in the session, so set it only to what they actually said. Leave it 0 when they have named no limit.

No markdown, no code fences, no prose outside the JSON.`, persona, goal, gameLine, ceiling, ceiling)
}

func (p *Planner) Converse(ctx context.Context, goal string, game Game, persona string, history []Turn, userText string) (PlanTalk, error) {
	if isStop(userText) {
		return PlanTalk{Say: "Alright — we'll stop here.", Ready: false}, errStopped
	}

	gameLine := ""
	ceiling := 1.0
	if game.Objective != "" && game.Key != "free" {
		ceiling = game.IntensityCeiling
		gameLine = fmt.Sprintf("\nThis is the game %q. Objective: %s Rules: %s. Never propose intensity above %.2f. Win: %s Lose: %s",
			game.Title, game.Objective, strings.Join(game.Rules, "; "), game.IntensityCeiling, game.Win, game.Lose)
	}

	sys := plannerConversePrompt(persona, goal, gameLine, ceiling)
	sys = strings.ReplaceAll(sys, "LIMITSEC", fmt.Sprintf("%.0f", maxContinuousSec))

	msgs := []llm.Message{{Role: llm.RoleSystem, Content: sys}}
	msgs = append(msgs, llm.Message{Role: llm.RoleUser, Content: "Conversation so far:\n" + transcript(history, 10)})
	if strings.TrimSpace(userText) != "" {
		msgs = append(msgs, llm.Message{Role: llm.RoleUser, Content: "The user just said: " + userText})
	}

	raw, err := p.llm.Complete(ctx, llm.Request{Messages: msgs})
	if err != nil {
		return PlanTalk{}, err
	}
	var pt PlanTalk
	if obj := extractJSONObject(raw); obj != "" {
		_ = json.Unmarshal([]byte(obj), &pt)
	}
	if strings.TrimSpace(pt.Say) == "" {
		pt.Say = planSay(raw)
	}
	if pt.Plan.TargetIntensity > ceiling {
		pt.Plan.TargetIntensity = ceiling
	}
	if pt.Plan.TargetIntensity < 0 {
		pt.Plan.TargetIntensity = 0
	}
	return pt, nil
}

// errStopped signals the user asked to stop during planning.
var errStopped = fmt.Errorf("stopped by user")

// Monitor is the oversight agent. It reviews the latest turn and decides how
// the session should proceed. It is where a real sensor feed will plug in.
type Monitor struct{ llm *llm.Client }

// NewMonitor builds a Monitor over an LLM client.
func NewMonitor(c *llm.Client) *Monitor { return &Monitor{llm: c} }

// Review judges the turn just taken under the current plan. deepReview asks
// for a full model judgement (used periodically to catch phase transitions);
// otherwise the model is consulted only when the user's words carry a concern
// signal, and calm turns resolve to "continue" locally with no LLM call.
func (m *Monitor) Review(ctx context.Context, goal string, game Game, plan Plan, lastUser string, turn Turn, deepReview bool, duty Progress) (Watch, error) {
	// Fast local check: an explicit stop always wins, no model needed.
	//
	// Built-in words only. A word the user chose is caught upstream in
	// Session.Send, which checks before any model is consulted and vents
	// before it returns, so a chosen safeword never reaches this far. These
	// are the backstop for the words that always work.
	if isStop(lastUser) {
		return Watch{Decision: "stop", Reason: "user asked to stop", Safeword: true}, nil
	}

	// Cheap path: a calm turn with no concern words and no scheduled deep
	// review needs no model call. In a game the win/lose must be judged, so a
	// deep review is forced more often (see the caller) and this path is only
	// taken on plainly calm, mid-game turns.
	if !deepReview && !hasConcern(lastUser) {
		return Watch{Decision: "continue", Reason: "calm turn, plan holding"}, nil
	}

	gameLine := ""
	if game.Objective != "" && game.Key != "free" {
		gameLine = fmt.Sprintf("\nGame: %s. Win: %s Lose: %s\nIf this turn met the win condition set outcome \"won\"; if it met the lose condition set outcome \"lost\"; in either case decision must be \"stop\".",
			game.Title, game.Win, game.Lose)
	}

	planJSON, _ := json.Marshal(plan)
	actions, _ := json.Marshal(turn.Actions)
	sys := monitorSystemPrompt()

	user := fmt.Sprintf("Goal: %s\nCurrent plan: %s\nUser just said: %q\nOperator reply: %q\nActions taken: %s%s\n"+
		"Pump duty: %ds continuous, %ds total this session, peak level %.2f.",
		goal, string(planJSON), lastUser, turn.Text, string(actions), gameLine,
		duty.DutyContinuousSec, duty.DutyTotalSec, duty.DutyPeak)

	raw, err := m.llm.Complete(ctx, llm.Request{Messages: []llm.Message{
		{Role: llm.RoleSystem, Content: sys},
		{Role: llm.RoleUser, Content: user},
	}})
	if err != nil {
		return Watch{}, err
	}
	var w Watch
	if obj := extractJSONObject(raw); obj != "" {
		_ = json.Unmarshal([]byte(obj), &w)
	}
	switch w.Decision {
	case "continue", "adapt", "replan", "stop":
	default:
		w.Decision = "continue"
	}
	return w, nil
}

// transcript renders the last n turns as plain text for a prompt.
func transcript(history []Turn, n int) string {
	if n > 0 && len(history) > n {
		history = history[len(history)-n:]
	}
	var b strings.Builder
	for _, t := range history {
		who := "user"
		if t.Role == "machine" {
			who = "machine"
		}
		b.WriteString(who + ": " + t.Text + "\n")
	}
	if b.Len() == 0 {
		return "(nothing yet)"
	}
	return b.String()
}

// isStop catches explicit safewords/stop requests without an LLM call.
func isStop(s string) bool {
	// Normalize first. The old exact-match form missed "stop!", which is the
	// single most likely thing a person in distress types: any punctuation,
	// or any other word in the sentence, defeated it.
	words := safewordFields(s)
	if len(words) == 0 {
		return false
	}
	joined := " " + strings.Join(words, " ") + " "

	// "don't stop" is the one phrase that uses the word and means its
	// opposite. Checked before the word scan, so encouragement cannot halt a
	// session — halting on it would teach the user to avoid the very word
	// that stops the machine.
	for _, neg := range []string{" dont stop ", " do not stop ", " never stop ", " dont ever stop "} {
		if strings.Contains(joined, neg) {
			return false
		}
	}

	// "stop <verb>ing" is a demand to change what the machine is doing, not
	// to halt it. "Stop being gentle with me" ended a live session at the
	// moment it was being told it was too gentle — the opposite of what was
	// asked, and it teaches the one lesson this system cannot afford to
	// teach: avoid the word "stop".
	//
	// Deliberately narrow. Only "stop" DIRECTLY followed by a behaviour
	// word, and only when no other stop word is present. "stop", "stop
	// now", "stop it", "please stop" and "stop, I am done" all still halt,
	// because a safeword that goes unheard costs far more than a session
	// halted by mistake.
	if stopsABehaviourNotTheMachine(words) {
		return false
	}

	// Any whole word. Matching on words, not substrings, so "stopper" does
	// not trip it. Erring toward stopping: a session halted by mistake costs
	// a restart, a safeword that goes unheard costs much more.
	for _, w := range words {
		if w == "red" || w == "stop" || w == "safeword" || w == "halt" {
			return true
		}
	}
	return false
}

// safewordFields lowercases, replaces every non-letter with a space, and
// splits. Apostrophes are dropped rather than spaced so "don't" becomes
// "dont" as one word.
func safewordFields(s string) []string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("'", "", "\u2019", "").Replace(s)
	f := func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r
		}
		return ' '
	}
	return strings.Fields(strings.Map(f, s))
}

// hasConcern flags user text that warrants a full Monitor review: hesitation,
// discomfort, a request to change pace, or a question. Calm or encouraging
// turns return false and skip the model call.
func hasConcern(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return false
	}
	if strings.Contains(s, "?") {
		return true
	}
	for _, w := range []string{
		"slow", "slower", "too much", "too fast", "too hard", "less",
		"wait", "pause", "hold on", "hurts", "hurt", "ow", "ouch",
		"no ", "not ", "don't like", "uncomfortable", "enough", "careful", "easy",
	} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// isGo reports whether the user has clearly said to begin.
//
// THE PLANNING STAGE WOULD NOT END WITHOUT THIS. The session left planning
// only when the model returned "ready": true, and across live runs it kept
// interrogating instead — asking for a safeword and for preferences on every
// one of five turns, after the user had already said "Go." Every turn came
// back with no actions, nothing ran, and the climax floor never armed,
// because it is gated on having left planning. The Converse prompt already
// instructs it to set ready on exactly these words. It did not.
//
// The user saying go IS the agreement the planning stage exists to reach, so
// it is read here instead of being asked of the model.
//
// Erring the opposite way from isStop: a stop is taken on any hint, a go
// only on a clear one. Starting by mistake is the costlier error, so an
// unrecognised go merely leaves the user in a conversation, which they can
// end by saying it more plainly.
func isGo(s string) bool {
	words := safewordFields(s)
	if len(words) == 0 {
		return false
	}
	joined := " " + strings.Join(words, " ") + " "

	// A safeword outranks everything, whatever else the sentence says.
	if isStop(s) {
		return false
	}

	// The negations that use the word and mean the opposite.
	for _, neg := range []string{
		" dont go ", " do not go ", " dont start ", " do not start ",
		" dont begin ", " not yet ", " dont do it ", " do not do it ",
	} {
		if strings.Contains(joined, neg) {
			return false
		}
	}

	// Hesitation cancels a go. "I was ready an hour ago but let's talk limits
	// first" is not permission to begin.
	//
	// These are phrases, not bare words: a plain " first " guard rejected
	// "Yes, two. Don't stop after the first one. Go." — a real sentence from
	// a live run, and about as clear a go as a person gives.
	for _, hold := range []string{
		" wait ", " hold on ", " lets talk ", " let us talk ", " but first ",
		" but lets ", " talk limits ", " discuss ", " options ", " not yet ",
	} {
		if strings.Contains(joined, hold) {
			return false
		}
	}

	// Multi-word signals.
	for _, p := range []string{
		" lets go ", " let us go ", " im ready ", " i am ready ", " do it ",
		" ok go ", " okay go ", " go ahead ", " green light ",
	} {
		if strings.Contains(joined, p) {
			return true
		}
	}

	// Single words, matched whole so "going" and "ready-ish" do not trip it.
	// "going" is deliberately absent: "I'm going to tell you what I want" is
	// not a start signal.
	for _, w := range words {
		switch w {
		case "go", "start", "begin", "ready":
			return true
		}
	}
	return false
}

// behaviourAfterStop are the words that turn "stop" into a request to stop
// DOING something rather than to stop the machine. A gerund, or one of the
// few bare verbs people use the same way.
var behaviourAfterStop = map[string]bool{
	"being": true, "teasing": true, "holding": true, "going": true,
	"treating": true, "messing": true, "playing": true, "asking": true,
	"edging": true, "denying": true, "waiting": true, "talking": true,
	"pretending": true, "fucking": true, "acting": true, "trying": true,
}

// stopsABehaviourNotTheMachine reports whether every "stop" in the sentence
// is followed by a behaviour, and no other stop word appears.
//
// If ANY stop word stands on its own — a bare "stop", or "red", "halt",
// "safeword" anywhere — this returns false and the machine halts. One
// sentence containing both a demand and a safeword is treated as a
// safeword.
func stopsABehaviourNotTheMachine(words []string) bool {
	sawStop := false
	for i, w := range words {
		switch w {
		case "red", "halt", "safeword":
			return false
		case "stop":
			if !stopIsNotAboutTheMachine(words, i) {
				return false
			}
			sawStop = true
		}
	}
	return sawStop
}

// stopObject are the words that, following "stop", make the speaker or
// somebody else the thing being stopped rather than the machine.
//
// "it" and "this" are deliberately ABSENT. "stop it" and "stop this" are
// plausible ways out, and a safety trigger is not the place to be clever
// about which one somebody meant.
var stopObject = map[string]bool{
	"me": true, "us": true, "him": true, "her": true, "them": true,
}

// stopIsNotAboutTheMachine reports whether the "stop" at words[i] is about
// something other than halting the machine.
//
// THIS NARROWS A SAFETY TRIGGER, so it is deliberately literal. Two shapes
// only, both found in real play:
//
//   - "stop ME" — the speaker is the OBJECT. "you can't stop me", "stop me
//     if you can", "try and stop me". In a denial scene being stopped is the
//     entire subject of conversation, so this comes up constantly.
//   - "I won't STOP", "I'm not going to STOP" — the speaker is refusing to
//     stop, which is the opposite of asking the machine to.
//
// Anything else containing "stop" still halts. A bare "stop" still halts.
func stopIsNotAboutTheMachine(words []string, i int) bool {
	// "stop <object>": the speaker is not the one asking.
	if i+1 < len(words) && stopObject[words[i+1]] {
		return true
	}
	// "... not/never going to/gonna/will stop": the speaker is refusing.
	if speakerRefusesToStop(words, i) {
		return true
	}
	// The original rule: "stop being gentle", "stop teasing me".
	return i+1 < len(words) && behaviourAfterStop[words[i+1]]
}

// speakerRefusesToStop looks backwards from a "stop" for a negation, within
// the short window a refusal actually spans ("I'm not going to stop",
// "I won't stop", "I'm never gonna stop").
func speakerRefusesToStop(words []string, i int) bool {
	negated := false
	for j := i - 1; j >= 0 && j >= i-5; j-- {
		switch words[j] {
		case "not", "never", "wont", "won't", "cant", "can't", "cannot", "aint", "ain't":
			negated = true
		case "i", "im", "i'm", "ill", "i'll", "we", "were", "we're":
			// A first-person subject before the negation completes the
			// shape: it is the SPEAKER who is not stopping.
			if negated {
				return true
			}
		case "please", "you", "machine":
			// "please don't stop" is handled elsewhere; "you can't stop"
			// without an object is still a halt.
			return false
		}
	}
	return false
}

// monitorSystemPrompt is what the Monitor is told about its job.
//
// Its own function so a test can read it. The duty paragraph in here was
// wrong in a way that cost four sessions: it claimed no limit was enforced
// in code, so the Monitor believed it was the only thing standing between
// the user and an overrun and stopped runs at roughly a third of the real
// allowance. A prompt that misstates the machine is a bug like any other,
// and this one is now pinned by tests.
func monitorSystemPrompt() string {
	return shellBriefing() + "\n\n" + fmt.Sprintf(`You are the MONITOR agent for an adult pleasure machine.
You do NOT talk to the user. You watch each turn and decide what happens next.

Reply with ONE JSON object and nothing else:
{"decision":"continue","reason":"short","safeword":false,"outcome":""}

Those values are an EXAMPLE of the shape, not literals to copy. decision is exactly ONE of: continue, adapt, replan, stop. Never answer with alternatives separated by "|" — that is not a value, and a reply containing it cannot be read.

- continue: the current plan is working, keep going.
- adapt: the operator should adjust tone/intensity but the plan still holds.
- replan: this phase is done or off-track; the planner should set a new arc.
- stop: the user wants to stop, is distressed, a safeword was used, or a game's win/lose condition was met.
- outcome: "" normally; "won" or "lost" only when a game resolves.

Pump duty is reported to you each turn. Continuous draw is the figure that
loads tissue — a long session with rests is not the same as an unbroken run.

THE HARD LIMIT IS ENFORCED IN CODE, at %.0f seconds of continuous draw. You
are not the only thing standing between this person and an overrun, and you
do not need to stop early to be safe. Below that figure, sustained intensity
is the machine working as intended — a climax phase in particular needs an
unbroken run, and cutting it short denies the person the thing they asked
for.

DUTY ALONE IS NOT A REASON TO STOP. "stop" ends the session and vents the
machine on somebody who did not ask for that. Pacing has its own answers: if
the continuous run has grown long for the intensity it is running at, say so
in your reason and choose "adapt" so the operator eases off, or "replan" to
work a rest into the arc. Keep "stop" for the person — their safeword, their
distress, their words, or a game resolving.`, maxContinuousSec)
}
