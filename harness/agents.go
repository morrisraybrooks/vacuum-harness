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
	Phase           string  `json:"phase"`            // e.g. warmup, tease, build, edge, cooldown
	TargetIntensity float64 `json:"target_intensity"` // 0..1 ceiling for this phase
	ApproxSeconds   int     `json:"approx_seconds"`   // rough length of the phase
	Mood            string  `json:"mood"`             // how the Operator should sound
	Note            string  `json:"note"`             // one line of guidance
}

// Watch is the Monitor's verdict on the turn that just happened.
type Watch struct {
	Decision string `json:"decision"` // continue | adapt | replan | stop
	Reason   string `json:"reason"`
	Safeword bool   `json:"safeword"` // user asked to stop / used a safeword
	Outcome  string `json:"outcome"`  // "", "won", or "lost" when a game resolves
}

// Planner is the strategic agent. It reads the goal and the story so far and
// decides the arc for the next stretch.
type Planner struct{ llm *llm.Client }

// NewPlanner builds a Planner over an LLM client.
func NewPlanner(c *llm.Client) *Planner { return &Planner{llm: c} }

// Plan produces the next Plan. prev may be the zero Plan at session start.
func (p *Planner) Plan(ctx context.Context, goal string, history []Turn, prev Plan) (Plan, error) {
	sys := fmt.Sprintf(`You are the PLANNER agent for an adult pleasure machine.
You do NOT talk to the user. You set the arc for the next stretch of the session.

User's goal: %s

Reply with ONE JSON object and nothing else:
{"phase":"warmup|tease|build|edge|cooldown","target_intensity":0.0-1.0,"approx_seconds":30-600,"mood":"how the operator should sound","note":"one line of tactical guidance"}

Move the session forward sensibly from where it is. Raise target_intensity gradually across phases toward the goal; back off for cooldown. Keep it coherent with what has already happened.`, goal)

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

// Monitor is the oversight agent. It reviews the latest turn and decides how
// the session should proceed. It is where a real sensor feed will plug in.
type Monitor struct{ llm *llm.Client }

// NewMonitor builds a Monitor over an LLM client.
func NewMonitor(c *llm.Client) *Monitor { return &Monitor{llm: c} }

// Review judges the turn just taken under the current plan. deepReview asks
// for a full model judgement (used periodically to catch phase transitions);
// otherwise the model is consulted only when the user's words carry a concern
// signal, and calm turns resolve to "continue" locally with no LLM call.
func (m *Monitor) Review(ctx context.Context, goal string, game Game, plan Plan, lastUser string, turn Turn, deepReview bool) (Watch, error) {
	// Fast local check: an explicit stop always wins, no model needed.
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
	sys := `You are the MONITOR agent for an adult pleasure machine.
You do NOT talk to the user. You watch each turn and decide what happens next.

Reply with ONE JSON object and nothing else:
{"decision":"continue|adapt|replan|stop","reason":"short","safeword":false,"outcome":""}

- continue: the current plan is working, keep going.
- adapt: the operator should adjust tone/intensity but the plan still holds.
- replan: this phase is done or off-track; the planner should set a new arc.
- stop: the user wants to stop, is distressed, a safeword was used, or a game's win/lose condition was met.
- outcome: "" normally; "won" or "lost" only when a game resolves.`

	user := fmt.Sprintf("Goal: %s\nCurrent plan: %s\nUser just said: %q\nOperator reply: %q\nActions taken: %s%s",
		goal, string(planJSON), lastUser, turn.Text, string(actions), gameLine)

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
	s = strings.ToLower(strings.TrimSpace(s))
	for _, w := range []string{"safeword", "red red", "stop stop", "please stop", "make it stop", "i want to stop"} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return s == "red" || s == "stop"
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
