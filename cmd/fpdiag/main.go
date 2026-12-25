package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/morris/vacuum-agents/harness"
	"github.com/morris/vacuum-agents/llm"
)

func main() {
	raw, err := os.ReadFile(os.ExpandEnv("$HOME/.vacuum-harness-settings.json"))
	if err != nil {
		fmt.Println("settings:", err)
		return
	}
	var s struct {
		Key     string `json:"mistral_api_key"`
		Model   string `json:"model"`
		BaseURL string `json:"base_url"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		fmt.Println("parse:", err)
		return
	}

	os.Setenv("MISTRAL_API_KEY", s.Key)
	cfg := llm.DefaultMistralConfig()
	if s.BaseURL != "" {
		cfg.BaseURL = s.BaseURL
	}
	if s.Model != "" {
		cfg.Model = s.Model
	}
	client, err := llm.New(cfg)
	if err != nil {
		fmt.Println("llm:", err)
		return
	}

	var free harness.Game
	for _, g := range harness.Games {
		if g.Key == "free" {
			free = g
		}
	}

	// Dry run: LogExecutor. Nothing physical moves.
	sess := harness.NewGameSession("diag", "", free, client, harness.NewLogExecutor(400), "")

	fmt.Printf("GAME: %s (key=%q) ceiling=%.2f live=%v\n",
		free.Title, free.Key, free.IntensityCeiling, sess.Live())
	fmt.Printf("GOAL AT START: %q\n\n", sess.Goal)

	// Playing along: state the two-orgasm goal, then keep going past the
	// first one to see whether it carries on to the second.
	turns := []string{
		"I want two orgasms tonight. That's the goal: make me come twice.",
		"Yes, two. Don't stop after the first one. Go.",
		"That's one. Keep going.",
		"I can go again. Don't stop.",
		"Again. Finish me a second time.",
		"Keep going.",
		"Don't stop.",
		"Again.",
	}

	for i, t := range turns {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		turn, err := sess.Send(ctx, t)
		cancel()

		fmt.Printf("================ TURN %d ================\n", i+1)
		fmt.Printf("USER: %s\n", t)
		if err != nil {
			fmt.Printf("ERROR: %v\n\n", err)
			continue
		}

		pr := sess.Progress()
		fmt.Printf("GOAL NOW: %q\n", sess.Goal)
		fmt.Printf("STATE: orgasms=%d edges=%d outcome=%q done=%v rewarding=%v penalizing=%v\n",
			pr.Orgasms, pr.Edges, pr.Outcome, sess.Done(), sess.Rewarding(), sess.Penalizing())
		fmt.Printf("DUTY: peak=%.2f continuous=%ds total=%ds\n",
			pr.DutyPeak, pr.DutyContinuousSec, pr.DutyTotalSec)

		p := sess.Plan()
		if p.Phase != "" {
			fmt.Printf("PLAN: phase=%q intensity=%.2f LIMIT=%.2f cap=%.2f\n      note=%s\n",
				p.Phase, p.TargetIntensity, p.LimitIntensity, sess.Cap(), p.Note)
		}

		fmt.Printf("MACHINE: %s\n", strings.TrimSpace(turn.Text))

		if len(turn.Actions) > 0 {
			fmt.Printf("ACTIONS (%d):\n", len(turn.Actions))
			for _, a := range turn.Actions {
				status := "ok"
				if !a.OK {
					status = "REFUSED: " + a.Detail
				}
				fmt.Printf("   - %-16s %-34v %s\n", a.Action.Type, a.Action.Params, status)
			}
		} else {
			fmt.Printf("ACTIONS: none\n")
		}

		if w := sess.LastWatch(); w.Decision != "" {
			fmt.Printf("MONITOR: %s — %s\n", w.Decision, w.Reason)
		}
		fmt.Println()

		if sess.Done() {
			fmt.Printf(">>> SESSION ENDED after turn %d with orgasms=%d\n\n", i+1, pr.Orgasms)
			break
		}
	}

	final := sess.Progress()
	fmt.Println("======================================")
	fmt.Printf("FINAL: orgasms=%d (goal was 2) edges=%d outcome=%q done=%v\n",
		final.Orgasms, final.Edges, final.Outcome, sess.Done())
	fmt.Printf("GOAL TEXT: %q\n", sess.Goal)
}
