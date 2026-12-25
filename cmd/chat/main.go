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
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/morris/vacuum-agents/config"
	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/harness"
	"github.com/morris/vacuum-agents/llm"
	"github.com/morris/vacuum-agents/machine"
	"github.com/morris/vacuum-agents/safety"
)

func main() {
	// Ctrl-C and systemd's SIGTERM both cancel ctx, which unwinds run()
	// through serveWithCleanup's deferred vent. Without this, the signal
	// kills the process outright and nothing vents.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

// run builds the server and serves until ctx is done or serving fails.
// Every exit path returns through here, so the deferred vent-and-release in
// serveWithCleanup always fires.
func run(ctx context.Context) error {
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
		return fmt.Errorf("llm init: %w", err)
	}

	newExec, mode, cleanup, sup := selectExecutorWithSensor()
	defer cleanup()
	mgr := harness.NewManager(client, newExec, "")

	// The supervisor polls for as long as the server runs, and stops before
	// the lines are handed back.
	if sup != nil {
		supCtx, stopSup := context.WithCancel(ctx)
		supDone := make(chan struct{})
		go func() {
			defer close(supDone)
			_ = sup.Run(supCtx)
		}()
		defer func() {
			stopSup()
			<-supDone
		}()
		mgr.SetSupervisor(sup)
		// The machine-level hooks were wired in selectExecutorWithSensor,
		// which has no manager. Chain the session side on here, after the
		// vent, so a pressure stop ends every live session rather than only
		// the one that emits the next action.
		sup.SetActions(sup.OnBackOff(), func(reason string) error {
			err := sup.OnStop()(reason)
			mgr.StopAll(reason)
			return err
		})
	}

	// The console remembers its own sessions. The history it writes is the
	// only record this machine keeps of what was actually played.
	mem := openChatMemory(chatMemoryPath())
	defer mem.Close()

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
	mux.HandleFunc("/history", handleHistory(mem))
	mux.HandleFunc("/api/chat/new", handleNew(mgr, mem))
	mux.HandleFunc("/api/chat/send", handleSend(mgr, mem))
	mux.HandleFunc("/api/chat/stop", handleStop(mgr, mem))
	mux.HandleFunc("/api/chat/pause", handlePause(mgr))
	mux.HandleFunc("/api/chat/status", handleStatus(mgr))
	mux.HandleFunc("/api/games", handleGames)
	mux.HandleFunc("/api/patterns", handlePatterns)
	mux.HandleFunc("/api/chat/pattern", handlePattern(mgr))

	log.Printf("vacuum chat (%s) listening on http://%s", mode, addr)
	log.Printf("Settings file: %s", settingsFile)
	return serveWithCleanup(ctx, &http.Server{Addr: addr, Handler: mux}, cleanup)
}

// shutdownGrace bounds the graceful drain: in-flight turns get this long to
// finish before the server is closed out from under them. A var, not a
// const, so a test can shorten it.
var shutdownGrace = 5 * time.Second

// serve runs srv until ctx is done or listening fails.
//
// On cancellation it drains the server gracefully and returns nil: a
// requested shutdown is not a failure. http.ErrServerClosed is likewise not
// an error. Anything else — a port already in use, most often — comes back
// to the caller.
func serve(ctx context.Context, srv *http.Server) error {
	// Buffered so the serving goroutine can always finish, even once this
	// function has returned down the ctx.Done() path.
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()

	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		if err := srv.Shutdown(sctx); err != nil {
			// Say plainly that the stop was dirty. Still not an error to the
			// caller -- the vent has to happen either way, and refusing to
			// return would delay it -- but an operator reading the log must
			// not have to decode "context deadline exceeded" to learn that
			// requests were cut off.
			log.Printf("chat: drain did not finish within %s (%v); in-flight requests were cut off", shutdownGrace, err)
		}
		return nil
	}
}

// serveWithCleanup is serve with cleanup guaranteed to run before it
// returns, on every path serve can take.
//
// This is the whole fix: a deferred call in a function that RETURNS does
// run, where the old defer above log.Fatal(ListenAndServe(...)) never did,
// because log.Fatal exits via os.Exit and os.Exit skips defers.
//
// `defer` is the whole of the once-per-call guarantee — serve has one
// return per call, so cleanup runs exactly once here. It is deliberately
// NOT wrapped in a sync.Once local to this function: a local Once has no
// second caller to contend with, so it would read as a concurrency
// safeguard while guaranteeing nothing. Not-venting-twice is the machine's
// invariant, and it is enforced where the machine is, by ventOnce.
func serveWithCleanup(ctx context.Context, srv *http.Server, cleanup func()) error {
	defer cleanup()
	return serve(ctx, srv)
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
	newExec, mode, cleanup, _ := selectExecutorWithSensor()
	return newExec, mode, cleanup
}

// selectExecutorWithSensor is selectExecutor plus the pressure supervisor a
// live session runs under. The supervisor is nil in every dry-run mode: a
// session with no hardware has nothing to supervise.
func selectExecutorWithSensor() (func() harness.Executor, string, func(), *harness.Supervisor) {
	dry := func() harness.Executor { return harness.NewLogExecutor(500) }
	noCleanup := func() {}

	// THE GUARDIAN RUNS IN DRY-RUN TOO. Not for safety — nothing physical
	// happens here — but because this is the mode the machine is actually
	// played in, and a protection that only exists on hardware is one nobody
	// ever sees working or failing until it matters.
	guarded := func() harness.Executor {
		return harness.NewGuardedExecutor(harness.NewLogExecutor(500),
			newGuardianVetoer(safety.NewSafetyGuardianAgent(), nil))
	}

	if !truthy(os.Getenv("HARDWARE_LIVE")) {
		return guarded, "DRY-RUN hardware (guarded)", noCleanup, nil
	}

	chipPath := os.Getenv("GPIO_CHIP")
	if chipPath == "" {
		chipPath = "/dev/gpiochip0"
	}
	spiDevice := os.Getenv("SPI_DEVICE")
	if spiDevice == "" {
		spiDevice = "/dev/spidev0.0"
	}

	m, reader, err := machine.OpenWithSensor(chipPath, spiDevice, adc.DefaultSPISpeedHz)
	if err != nil {
		log.Printf("HARDWARE_LIVE set but GPIO %q unavailable (%v); falling back to DRY-RUN", chipPath, err)
		return dry, "DRY-RUN hardware (live requested, no GPIO)", noCleanup, nil
	}

	// A live session must not start blind: pressure supervision is the only
	// thing watching while cmd/estop cannot run alongside it.
	if err := checkSensor(reader); err != nil {
		log.Printf("HARDWARE_LIVE set but the pressure sensor is unreadable (%v); falling back to DRY-RUN rather than driving blind", err)
		_ = m.Close()
		return dry, "DRY-RUN hardware (live requested, no sensor)", noCleanup, nil
	}

	log.Printf("HARDWARE_LIVE: driving real actuator on %s", chipPath)
	// One machine owns the GPIO lines; every session shares it (single-user
	// device). Vent and release on shutdown.
	// The guardian every action is now put to, and the seal monitor that can
	// stop it. Both were promised by comments in harness that went unkept for
	// the life of the chat path; those comments now describe real wiring.
	//
	// No current-intensity source exists on the machine, so the adapter is
	// given none: an absolute level is then sent as the whole increase, which
	// makes the guardian stricter rather than trusting a stale number.
	guardian := safety.NewSafetyGuardianAgent()
	exec := harness.NewGuardedExecutor(
		harness.NewHardwareExecutor(m),
		newGuardianVetoer(guardian, nil),
	)
	_, stopDetach := wireChatDetachment(reader, m, guardian)
	ventCleanup := ventOnce(m)
	cleanup := func() { stopDetach(); ventCleanup() }

	th, err := pressureThresholds(configPath())
	if err != nil {
		// A ladder that cannot protect anything is not a reason to run
		// without one.
		log.Printf("HARDWARE_LIVE set but the pressure ladder is invalid (%v); falling back to DRY-RUN", err)
		cleanup()
		return dry, "DRY-RUN hardware (live requested, bad pressure ladder)", noCleanup, nil
	}
	sup := harness.NewSupervisor(reader, th, pressurePollHz)
	// The supervisor acts on the machine itself. Without this it only
	// published a rung, and nothing cut the pump until the Operator happened
	// to emit another action — so between turns the machine could keep
	// drawing above the stop threshold while the screen said STOPPING.
	//
	// onStop vents first and ends the sessions second: the hardware comes
	// before the bookkeeping.
	sup.SetActions(
		func() error { return m.SetIntensity(0) },
		func(reason string) error {
			log.Printf("pressure STOP: %s", reason)
			return m.SafeState()
		},
	)
	log.Printf("pressure supervision: back off at %.1f mmHg, stop at %.1f mmHg, polling %d Hz",
		th.WarnMmHg, th.StopMmHg, pressurePollHz)

	return func() harness.Executor { return exec }, "LIVE hardware (guarded)", cleanup, sup
}

// pressurePollHz is how often a live session reads the sensor. The ladder
// itself is NOT a constant here: it comes from config/harness.yaml, so that
// editing warning_threshold_mmhg actually changes what the machine does.
const pressurePollHz = 20

// configPath is where the harness config lives. CHAT_CONFIG overrides, the
// same way CHAT_SETTINGS does for the LLM settings.
func configPath() string {
	if p := os.Getenv("CHAT_CONFIG"); p != "" {
		return p
	}
	return "config/harness.yaml"
}

// pressureThresholds reads the ladder from the harness config.
//
// The numbers live in safety.pressure_limits, are clamped to the floor in
// safety/limits on load, and are reported by the API. An absent file falls
// back to the package defaults, which are the same values the shipped file
// carries; a file that parses but asks for a ladder that cannot protect
// anything is an error, not something to quietly ignore.
func pressureThresholds(path string) (harness.Thresholds, error) {
	cfg, clamps, err := config.Load(path)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("pressure: no config at %s; using the default ladder", path)
			return harness.DefaultThresholds(), nil
		}
		return harness.Thresholds{}, err
	}
	for _, cl := range clamps {
		log.Printf("pressure: %s clamped to %.1f (asked for %.1f)", cl.Field, cl.Applied, cl.Requested)
	}
	pl := cfg.Safety.PressureLimits
	return harness.ThresholdsFromConfig(pl.WarningThresholdMmHg, pl.MaxPressureMmHg)
}

// checkSensor refuses a live session whose pressure sensor cannot be read at
// all. One dead channel among three is tolerated — supervision still has two
// — but no readable channel means no supervision, and starting anyway is the
// blind session this subsystem exists to end.
func checkSensor(r adc.Reader) error {
	s := harness.TakeSample(r, harness.PressureChannels(), time.Now())
	if s.Fault != nil {
		return s.Fault
	}
	if s.Railed {
		// Not missing data: a reading at or above where the sensor can
		// measure. Starting a session on it would start one already past
		// the stop threshold.
		return fmt.Errorf("pressure channel %d is pinned at the rail", s.RailedChannel)
	}
	return nil
}

// venter is the shutdown face of the machine: vent, then release. Narrow so
// a test can watch what happens when either half fails.
type venter interface {
	SafeState() error
	Close() error
}

// ventAndRelease drives the machine safe and hands the lines back, logging
// either failure instead of discarding it.
//
// A failed vent is the one thing an operator must see in the log: the pump
// may still be running. Close is attempted even when the vent fails —
// ActuatorMachine.Close vents again on its way out, so it is a second chance
// at safe, not a reason to give up on one.
// ventOnce returns a cleanup func that vents and releases m exactly once,
// however often and from however many goroutines it is called.
//
// The guarantee belongs here rather than at a call site because it is about
// the hardware, not about control flow: releasing the same GPIO lines twice,
// or venting while a release is in flight, races the device. Holding it next
// to the machine means a second caller added later cannot reintroduce the
// race by forgetting to guard its own path.
func ventOnce(m venter) func() {
	var once sync.Once
	return func() { once.Do(func() { ventAndRelease(m) }) }
}

func ventAndRelease(m venter) {
	if err := m.SafeState(); err != nil {
		log.Printf("chat: VENT FAILED on shutdown: %v -- check the machine", err)
	}
	if err := m.Close(); err != nil {
		log.Printf("chat: releasing hardware: %v", err)
	}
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

func handleNew(mgr *harness.Manager, mem *chatMemory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Goal    string `json:"goal"`
			Game    string `json:"game"`
			Pattern string `json:"pattern"`
		}
		// A body that does not parse is refused outright. Folding this into
		// the "goal or game required" check let a truncated body that had
		// already set one field fall through to CreateGame, starting a
		// hardware session from a partial parse.
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
			return
		}
		// A pattern picked before the session starts is validated HERE, at
		// the boundary, for the same reason handlePattern validates one
		// mid-session: the page is cached and editable, and an unknown mode
		// must not reach session creation.
		goal := body.Goal
		var startPattern harness.Mode
		if body.Pattern != "" {
			m, err := validatePattern(body.Pattern)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			startPattern = m
			// It goes in as an opening ask to the Planner, which is decision
			// 1: a preset becomes a plan and never reaches hardware direct.
			if goal != "" {
				goal += " "
			}
			goal += patternAsk(m)
		}
		// A game, a goal or a pattern is required; any one alone is enough.
		if goal == "" && body.Game == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "goal, game or pattern required"})
			return
		}
		s := mgr.CreateGame(goal, body.Game)
		// A preset chosen before the session starts is recorded on it too,
		// so the Operator's opening turn already carries the playbook.
		if startPattern != "" {
			if err := s.SetActivePattern(startPattern); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
		}
		mem.Started(s.ID, body.Game, goal)
		// Let the machine take the opening turn from the goal/game.
		ctx, cancel := context.WithTimeout(r.Context(), harness.TurnBudgetSeconds*time.Second)
		defer cancel()
		turn, err := s.Send(ctx, "")
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		// A safeword written into the goal box is armed at construction;
		// this is where the person is told about it.
		turn = withSafewordNotice(s, turn)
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

func handleSend(mgr *harness.Manager, mem *chatMemory) http.HandlerFunc {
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
		ctx, cancel := context.WithTimeout(r.Context(), harness.TurnBudgetSeconds*time.Second)
		defer cancel()
		turn, err := mgr.Send(ctx, body.SessionID, body.Text)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		// Send succeeded, so the session existed a moment ago; it can still
		// be gone by now. Report that rather than dereferencing nil.
		s, ok := mgr.Get(body.SessionID)
		if !ok {
			writeJSON(w, http.StatusGone, map[string]string{"error": "session is no longer available"})
			return
		}
		// Every other way a session ends runs through here: the word
		// "stop", a safeword, or the arc simply finishing. Ended is
		// idempotent, so a session stopped by the button and then seen
		// done here is still remembered once.
		if s.Done() {
			mem.Ended(s.ID, outcomeOf(s, "session finished"))
		}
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
