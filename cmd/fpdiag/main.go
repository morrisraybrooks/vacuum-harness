package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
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
	fmt.Printf("GAME: %s (key=%q) ceiling=%.2f\n\n", free.Title, free.Key, free.IntensityCeiling)

	// Dry run: LogExecutor, nothing physical.
	sess := harness.NewGameSession("diag", "", free, client, harness.NewLogExecutor(200), "")

	turns := []string{
		"I want you to make me have an orgasm.",
		"Yes. That's the goal. Make me come.",
		"Go. I'm ready.",
	}

	for i, t := range turns {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		turn, err := sess.Send(ctx, t)
		cancel()
		fmt.Printf("================ TURN %d ================\n", i+1)
		fmt.Printf("USER: %s\n", t)
		if err != nil {
			fmt.Printf("ERROR: %v\n\n", err)
			continue
		}
		fmt.Printf("planning=%v done=%v\n", sess.Planning(), sess.Done())
		fmt.Printf("MACHINE: %s\n", turn.Text)
		if len(turn.Actions) > 0 {
			fmt.Printf("ACTIONS: %d\n", len(turn.Actions))
			for _, a := range turn.Actions {
				fmt.Printf("   - %s %v\n", a.Action.Type, a.Action.Params)
			}
		} else {
			fmt.Printf("ACTIONS: none\n")
		}
		w := sess.LastWatch()
		if w.Decision != "" {
			fmt.Printf("MONITOR: %s — %s\n", w.Decision, w.Reason)
		}
		p := sess.Plan()
		if p.Phase != "" {
			fmt.Printf("PLAN: phase=%q mood=%q intensity=%.2f note=%s\n", p.Phase, p.Mood, p.TargetIntensity, p.Note)
		}
		fmt.Println()
	}
}
