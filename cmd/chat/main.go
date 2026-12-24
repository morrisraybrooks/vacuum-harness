// Command chat serves the spicy AI chat window for the vacuum machine.
// The user sets a goal; the LLM agent plans and operates the machine turn
// by turn. Hardware runs in dry-run by default (CHAT_LIVE unset); set
// CHAT_LIVE=1 only once a real executor is wired.
//
// Run: set MISTRAL_API_KEY, then `go run ./cmd/chat` and open the printed URL.
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/morris/vacuum-agents/harness"
	"github.com/morris/vacuum-agents/llm"
	"github.com/morris/vacuum-agents/machine"
)

func main() {
	addr := os.Getenv("CHAT_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8099"
	}

	// Initialize settings store
	settingsFile := os.Getenv("CHAT_SETTINGS")
	if settingsFile == "" {
		settingsFile = os.ExpandEnv("$HOME/.vacuum-harness-settings.json")
	}
	store := NewSettingsStore(settingsFile)

	// Create LLM client from settings
	client, err := llmClientFromSettings(store.Get())
	if err != nil {
		log.Fatalf("llm init: %v", err)
	}

	newExec, mode, cleanup := selectExecutor()
	defer cleanup()
	mgr := harness.NewManager(client, newExec, "")

	mux := http.NewServeMux()
	mux.HandleFunc("/", handleIndex)
	mux.HandleFunc("/settings", func(w http.ResponseWriter, r *http.Request) {
		handleSettingsPage(w, r, store)
	})
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			handleGetSettings(w, r, store)
		} else if r.Method == http.MethodPost {
			handleSaveSettings(w, r, store, mgr)
		} else {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/chat/new", handleNew(mgr))
	mux.HandleFunc("/api/chat/send", handleSend(mgr))
	mux.HandleFunc("/api/games", handleGames)

	log.Printf("vacuum chat (%s) listening on http://%s", mode, addr)
	log.Printf("Settings file: %s", settingsFile)
	log.Fatal(http.ListenAndServe(addr, mux))
}

// llmClientFromSettings creates an LLM client from settings.
func llmClientFromSettings(s Settings) (*llm.Client, error) {
	// Use defaults for empty values
	if s.BaseURL == "" {
		s.BaseURL = "https://api.mistral.ai/v1"
	}
	if s.Model == "" {
		s.Model = "mistral-small-latest"
	}

	cfg := llm.Config{
		BaseURL:     s.BaseURL,
		Model:       s.Model,
		APIKey:      s.MistralAPIKey,   // Direct key takes precedence
		APIKeyEnv:   "MISTRAL_API_KEY", // Fallback to env var
		Temperature: s.Temperature,
		MaxTokens:   s.MaxTokens,
		SafePrompt:  s.SafePrompt,
	}
	return llm.New(cfg)
}

// selectExecutor decides dry-run vs live hardware from HARDWARE_LIVE. Live is
// chosen ONLY when HARDWARE_LIVE is truthy AND a GPIO chip opens; otherwise it
// falls back loudly to dry-run so a dev machine can never pretend to be live.
// It returns a per-session executor factory, a mode label, and a cleanup.
func selectExecutor() (func() harness.Executor, string, func()) {
	dry := func() harness.Executor { return harness.NewLogExecutor(500) }
	noCleanup := func() {}

	if !truthy(os.Getenv("HARDWARE_LIVE")) {
		return dry, "DRY-RUN hardware", noCleanup
	}

	chipPath := os.Getenv("GPIO_CHIP")
	if chipPath == "" {
		chipPath = "/dev/gpiochip0"
	}
	m, err := machine.Open(chipPath)
	if err != nil {
		log.Printf("HARDWARE_LIVE set but GPIO %q unavailable (%v); falling back to DRY-RUN", chipPath, err)
		return dry, "DRY-RUN hardware (live requested, no GPIO)", noCleanup
	}

	log.Printf("HARDWARE_LIVE: driving real actuator on %s", chipPath)
	// One machine owns the GPIO lines; every session shares it (single-user
	// device). Vent and release on shutdown.
	exec := harness.NewHardwareExecutor(m)
	cleanup := func() {
		_ = m.SafeState()
		_ = m.Close()
	}
	return func() harness.Executor { return exec }, "LIVE hardware", cleanup
}

func truthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func handleNew(mgr *harness.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Goal string `json:"goal"`
			Game string `json:"game"`
		}
		// A game or a goal (or both) is required; a game alone is enough.
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || (body.Goal == "" && body.Game == "" && body.Game != "free") {
			if body.Game == "" && body.Goal == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "goal or game required"})
				return
			}
		}
		s := mgr.CreateGame(body.Goal, body.Game)
		// Let the machine take the opening turn from the goal/game.
		ctx, cancel := context.WithTimeout(r.Context(), 100*time.Second)
		defer cancel()
		turn, err := s.Send(ctx, "")
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"session_id": s.ID,
			"live":       s.Live(),
			"turn":       turn,
			"plan":       s.Plan(),
			"watch":      s.LastWatch(),
			"game":       s.Game,
			"progress":   s.Progress(),
			"planning":   s.Planning(),
			"done":       s.Done(),
		})
	}
}

func handleSend(mgr *harness.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			SessionID string `json:"session_id"`
			Text      string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.SessionID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session_id and text required"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 100*time.Second)
		defer cancel()
		turn, err := mgr.Send(ctx, body.SessionID, body.Text)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		s, _ := mgr.Get(body.SessionID)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"turn":     turn,
			"plan":     s.Plan(),
			"watch":    s.LastWatch(),
			"game":     s.Game,
			"progress": s.Progress(),
			"planning": s.Planning(),
			"done":     s.Done(),
		})
	}
}

// handleGames lists the catalog for the picker.
func handleGames(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"games": harness.Games})
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(indexHTML))
}
