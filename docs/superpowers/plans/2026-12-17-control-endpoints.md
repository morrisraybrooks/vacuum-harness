# Control Endpoints Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the Go harness the control endpoints every button in the UI design needs, on an HTTP server that can actually be shut down and that will not take commands from a web page on the LAN.

**Architecture:** Split `api/handlers.go` into a lifecycle file, a middleware file and a control file. The server gains a real `*http.Server` handle with graceful shutdown and a configurable bind address defaulting to loopback. Control endpoints reach `GameDirector` through `Orchestrator.GetAgent`.

**Tech Stack:** Go 1.21, `gorilla/mux` (already a dependency), stdlib `net/http`, `net/http/httptest` for tests.

**Spec:** `docs/superpowers/specs/2026-12-17-ui-port-design.md`, with `docs/superpowers/specs/2026-12-17-config-layer-design.md` for the safety posture.

## Scope

This plan covers **only** the control endpoints. The config layer, the UI port and the games each get their own plan. This one produces working, testable software on its own: a server that starts, takes session commands, and stops.

## Global Constraints

- Go 1.21, no cgo, must cross-build for Pi 4: `GOOS=linux GOARCH=arm64 CGO_ENABLED=0`.
- **No endpoint in this plan may stop, trip, reset or otherwise act on the emergency stop.** The e-stop is a separate binary; the physical button on GPIO 21 is the only emergency control. (`ui-port-design.md` §4.5)
- Existing read endpoints keep their paths and response shapes: `/api/v1/health`, `/api/v1/ping`, `/api/v1/status`, `/api/v1/info`, `/api/v1/agents`.
- Agent IDs are those registered in `cmd/server/main.go`; the game agent's ID is `game_director`.
- Every new exported symbol gets a doc comment, per the existing files.

## Why the first two tasks come before any endpoint

Three defects in `api/handlers.go` make control endpoints unsafe as it stands, all verified:

1. `Start()` calls `http.ListenAndServe(addr, router)` in a bare goroutine with no `*http.Server` handle. `Stop()` sets `isRunning = false` and returns — **the listener keeps serving**. A "stopped" server would still accept control commands.
2. `addr := fmt.Sprintf(":%d", s.port)` binds every interface. Confirmed at runtime: `LISTEN *:8080`. The harness is reachable from the LAN.
3. `corsMiddleware` sets `Access-Control-Allow-Origin: *`. With POST control endpoints, any web page the user visits could drive the machine.

`isRunning` is also read and written from different goroutines with no lock — the same class of race fixed in `f693ff4`.

## Review Focus

Failure modes the spec implies that no task's happy path exercises. Each has a test in the task that owns it.

1. **A control request arriving after `Stop()`** — must be refused, because the listener must no longer exist. (Task 1)
2. **A state-changing request from a disallowed origin** — must be rejected before reaching a handler, or any page on the LAN can drive the machine. (Task 2)
3. **A control request naming a session that does not exist** — must be 404, not a panic or a silent success. (Task 4)
4. **A malformed or empty JSON body on a POST** — must be 400 with a message, not a 500. (Task 4)
5. **A second `start` on an already-running session** — must be refused with a clear status, not silently double-started. (Task 4)

---

### Task 1: Server lifecycle that can actually stop

**Files:**
- Create: `api/server.go`
- Modify: `api/handlers.go` — remove `Start`, `Stop`, `NewServer`, the `Server` struct and `corsMiddleware`; keep the five read handlers
- Test: `api/server_test.go`

**Interfaces:**
- Consumes: nothing from earlier tasks.
- Produces:
  - `type Server struct` with unexported fields and a `sync.RWMutex`
  - `func NewServer(port int) *Server` — unchanged signature, defaults `bindHost` to `"127.0.0.1"`
  - `func (s *Server) SetBindHost(host string)`
  - `func (s *Server) SetMessageBus(bus *core.MessageBus)` — unchanged
  - `func (s *Server) SetOrchestrator(o *core.Orchestrator)` — unchanged
  - `func (s *Server) Start() error`
  - `func (s *Server) Stop(ctx context.Context) error`
  - `func (s *Server) Addr() string` — the bound address, valid after `Start`
  - `func (s *Server) IsRunning() bool`

- [x] **Step 1: Write the failing tests**

```go
func TestStopClosesTheListener(t *testing.T) {
    s := NewServer(0)
    if err := s.Start(); err != nil { t.Fatalf("Start: %v", err) }
    addr := s.Addr()

    resp, err := http.Get("http://" + addr + "/api/v1/health")
    if err != nil { t.Fatalf("health before Stop: %v", err) }
    resp.Body.Close()

    ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
    defer cancel()
    if err := s.Stop(ctx); err != nil { t.Fatalf("Stop: %v", err) }

    if _, err := http.Get("http://" + addr + "/api/v1/health"); err == nil {
        t.Fatal("server still serving after Stop: the listener was never closed")
    }
}

func TestDefaultBindIsLoopback(t *testing.T) {
    s := NewServer(0)
    if err := s.Start(); err != nil { t.Fatalf("Start: %v", err) }
    defer s.Stop(context.Background())

    host, _, err := net.SplitHostPort(s.Addr())
    if err != nil { t.Fatalf("SplitHostPort(%q): %v", s.Addr(), err) }
    if host != "127.0.0.1" {
        t.Errorf("bound to %q, want 127.0.0.1 — binding every interface exposes control endpoints to the LAN", host)
    }
}

func TestIsRunningIsRaceFree(t *testing.T) {
    s := NewServer(0)
    if err := s.Start(); err != nil { t.Fatalf("Start: %v", err) }
    var wg sync.WaitGroup
    for i := 0; i < 50; i++ {
        wg.Add(1)
        go func() { defer wg.Done(); _ = s.IsRunning() }()
    }
    wg.Wait()
    if err := s.Stop(context.Background()); err != nil { t.Fatalf("Stop: %v", err) }
    if s.IsRunning() { t.Error("IsRunning true after Stop") }
}
```

- [x] **Step 2: Run the tests to verify they fail**

Run: `go test ./api/ -run "TestStopClosesTheListener|TestDefaultBindIsLoopback|TestIsRunningIsRaceFree" -v`
Expected: FAIL — `Stop` takes no `context.Context` argument, and `Addr`, `IsRunning`, `SetBindHost` are undefined.

- [x] **Step 3: Implement the lifecycle in `api/server.go`**

Port `0` must produce a real bound port, so create the listener with `net.Listen` and keep it on the struct, then serve it with `(*http.Server).Serve`. `Addr()` returns `listener.Addr().String()`. `Stop` calls `(*http.Server).Shutdown(ctx)`. Guard every field access with the mutex, and do not hold it across `Shutdown`.

Move the five read handlers' route registrations into a `routes()` method on `Server` so Task 3 and Task 4 can add to one place.

- [x] **Step 4: Run the tests to verify they pass**

Run: `go test ./api/ -race -count=1 -v`
Expected: PASS, no data races.

- [x] **Step 5: Update the caller**

`cmd/server/main.go` calls `s.apiServer.Stop()`. Give it a context with a 5 second timeout. The server must be stopped **before** `orchestrator.StopAll()`, so no request can touch an agent mid-shutdown.

- [x] **Step 6: Verify the binary still starts and stops**

Run: `make build && ./bin/vacuum-agents & sleep 3; kill -TERM %1; sleep 2; ss -ltnp | grep 8080 || echo "port released"`
Expected: `port released`, and the log shows agents stopping.

- [x] **Step 7: Commit**

```bash
git add api/server.go api/handlers.go api/server_test.go cmd/server/main.go
git commit -m "fix(api): server that can be shut down and binds loopback by default"
```

---

### Task 2: Origin policy for state-changing requests

**Files:**
- Create: `api/middleware.go`, `api/middleware_test.go`
- Modify: `api/server.go` — install the middleware in `routes()`

**Interfaces:**
- Consumes: `Server.routes()` from Task 1.
- Produces:
  - `func (s *Server) SetAllowedOrigins(origins []string)` — default `nil`
  - `func corsMiddleware(allowed []string) mux.MiddlewareFunc`

Safe methods (`GET`, `HEAD`, `OPTIONS`) keep working from any origin so the existing dashboard page is unaffected. State-changing methods require an `Origin` header present in the allowed list; a request with no `Origin` header is treated as same-origin and allowed, which is what a kiosk browser and `curl` both send.

- [x] **Step 1: Write the failing tests**

```go
func TestPostFromDisallowedOriginIsRejected(t *testing.T) {
    s := NewServer(0)
    s.SetAllowedOrigins([]string{"http://localhost:8090"})
    req := httptest.NewRequest(http.MethodPost, "/api/v1/session/start", nil)
    req.Header.Set("Origin", "http://evil.example")
    rec := httptest.NewRecorder()
    s.routes().ServeHTTP(rec, req)
    if rec.Code != http.StatusForbidden {
        t.Errorf("got %d, want 403 — a page on the LAN must not drive the machine", rec.Code)
    }
}

func TestGetFromAnyOriginIsAllowed(t *testing.T) {
    s := NewServer(0)
    s.SetAllowedOrigins([]string{"http://localhost:8090"})
    req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
    req.Header.Set("Origin", "http://evil.example")
    rec := httptest.NewRecorder()
    s.routes().ServeHTTP(rec, req)
    if rec.Code != http.StatusOK { t.Errorf("got %d, want 200", rec.Code) }
}

func TestPostWithNoOriginHeaderIsAllowed(t *testing.T) {
    s := NewServer(0)
    s.SetAllowedOrigins([]string{"http://localhost:8090"})
    req := httptest.NewRequest(http.MethodPost, "/api/v1/session/start", nil)
    rec := httptest.NewRecorder()
    s.routes().ServeHTTP(rec, req)
    if rec.Code == http.StatusForbidden {
        t.Error("a request with no Origin header is same-origin or a CLI; it must not be rejected")
    }
}
```

- [x] **Step 2: Run the tests to verify they fail**

Run: `go test ./api/ -run "Origin" -v`
Expected: FAIL — `SetAllowedOrigins` undefined.

- [x] **Step 3: Implement `api/middleware.go`**

`Access-Control-Allow-Methods` becomes `GET, POST, OPTIONS`. Echo back the request's own `Origin` when it is allowed rather than `*`, since `*` and credentials cannot be combined and echoing is what a preflight needs.

- [x] **Step 4: Run the tests to verify they pass**

Run: `go test ./api/ -race -count=1 -v`
Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add api/middleware.go api/middleware_test.go api/server.go
git commit -m "feat(api): reject state-changing requests from disallowed origins"
```

---

### Task 3: Reach GameDirector and report session state

**Files:**
- Create: `api/control.go`, `api/control_test.go`
- Modify: `api/server.go` — register the route in `routes()`

**Interfaces:**
- Consumes: `Server.routes()` (Task 1), `corsMiddleware` (Task 2).
- Produces:
  - `func (s *Server) gameDirector() (*game.GameDirector, error)` — looks up `"game_director"` via `Orchestrator.GetAgent` and type-asserts; returns an error when the orchestrator is unset or the agent is missing
  - `GET /api/v1/session` → `handleSession`

`handleSession` returns the current session from `GameDirector.GetCurrentGame()`. When there is none it returns `200` with `{"active": false}` — a UI polling for state should not have to treat "nothing running" as an error.

- [x] **Step 1: Write the failing tests**

```go
func TestSessionReportsNoActiveGame(t *testing.T) {
    s := newTestServerWithGameDirector(t)
    req := httptest.NewRequest(http.MethodGet, "/api/v1/session", nil)
    rec := httptest.NewRecorder()
    s.routes().ServeHTTP(rec, req)

    if rec.Code != http.StatusOK { t.Fatalf("got %d, want 200", rec.Code) }
    var body map[string]any
    if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil { t.Fatalf("body: %v", err) }
    if body["active"] != false { t.Errorf("active = %v, want false", body["active"]) }
}

func TestSessionWithoutOrchestratorIsServiceUnavailable(t *testing.T) {
    s := NewServer(0) // no orchestrator set
    req := httptest.NewRequest(http.MethodGet, "/api/v1/session", nil)
    rec := httptest.NewRecorder()
    s.routes().ServeHTTP(rec, req)
    if rec.Code != http.StatusServiceUnavailable {
        t.Errorf("got %d, want 503", rec.Code)
    }
}
```

Write `newTestServerWithGameDirector(t *testing.T) *Server` in `api/control_test.go`: build a `core.Orchestrator`, register `game.NewGameDirector()`, initialize and start it, call `s.SetOrchestrator`, and `t.Cleanup` a `StopAll`.

- [x] **Step 2: Run the tests to verify they fail**

Run: `go test ./api/ -run "TestSession" -v`
Expected: FAIL — route `/api/v1/session` returns 404.

- [x] **Step 3: Implement `gameDirector()` and `handleSession` in `api/control.go`**

- [x] **Step 4: Run the tests to verify they pass**

Run: `go test ./api/ -race -count=1 -v`
Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add api/control.go api/control_test.go api/server.go
git commit -m "feat(api): read session state from GameDirector"
```

---

### Task 4: Session control endpoints

**Files:**
- Modify: `api/control.go`, `api/control_test.go`, `api/server.go`

**Interfaces:**
- Consumes: `Server.gameDirector()` (Task 3).
- Produces these routes, all `POST`:
  - `/api/v1/session/create` — body `{"gameType","gameMode","durationMs","targetEdges"}` → `201` with the session
  - `/api/v1/session/{id}/start` → `200`
  - `/api/v1/session/{id}/pause` → `200`
  - `/api/v1/session/{id}/resume` → `200`
  - `/api/v1/session/{id}/end` — body `{"outcome"}` → `200`

The exact `GameDirector` methods these call, verified against
`game/gamedirector.go`:

    CreateGame(gameConfig GameConfig) (*GameSession, error)   // :742
    StartGame(sessionID string) error                          // :827
    PauseGame(sessionID string, manual bool) error             // :883
    ResumeGame(sessionID string) error                         // :913
    EndGame(sessionID string, outcome GameOutcome) error       // :945
    GetGame(sessionID string) (*GameSession, bool)             // :1039

`PauseGame` takes a second argument. The HTTP pause endpoint passes
`manual = true`: a pause arriving over the API is always a person
pressing a button, never the engine pausing itself. Use `GetGame` for
the `404` check before attempting any transition.

Status codes: unknown session `404`; malformed or empty body `400`; a transition `GameDirector` refuses `409`; orchestrator unset `503`.

These correspond to the PAUSE / HOLD / END buttons in the controller face. **No endpoint here touches the e-stop.** `end` ends a session; it is not an emergency stop.

- [x] **Step 1: Write the failing tests**

```go
func TestStartUnknownSessionIs404(t *testing.T) {
    s := newTestServerWithGameDirector(t)
    req := httptest.NewRequest(http.MethodPost, "/api/v1/session/no-such-id/start", nil)
    rec := httptest.NewRecorder()
    s.routes().ServeHTTP(rec, req)
    if rec.Code != http.StatusNotFound { t.Errorf("got %d, want 404", rec.Code) }
}

func TestCreateWithMalformedBodyIs400(t *testing.T) {
    s := newTestServerWithGameDirector(t)
    req := httptest.NewRequest(http.MethodPost, "/api/v1/session/create", strings.NewReader("{not json"))
    rec := httptest.NewRecorder()
    s.routes().ServeHTTP(rec, req)
    if rec.Code != http.StatusBadRequest { t.Errorf("got %d, want 400", rec.Code) }
}

func TestCreateWithEmptyBodyIs400(t *testing.T) {
    s := newTestServerWithGameDirector(t)
    req := httptest.NewRequest(http.MethodPost, "/api/v1/session/create", nil)
    rec := httptest.NewRecorder()
    s.routes().ServeHTTP(rec, req)
    if rec.Code != http.StatusBadRequest { t.Errorf("got %d, want 400", rec.Code) }
}

func TestCreateThenStartThenPauseThenEnd(t *testing.T) {
    s := newTestServerWithGameDirector(t)
    id := createSession(t, s, `{"gameType":"edge_training","gameMode":"single_player","durationMs":600000,"targetEdges":5}`)

    for _, step := range []struct{ path string; body string }{
        {"start", ""}, {"pause", ""}, {"resume", ""}, {"end", `{"outcome":"victory"}`},
    } {
        rec := postSession(t, s, id, step.path, step.body)
        if rec.Code != http.StatusOK {
            t.Fatalf("%s: got %d, want 200 (body %s)", step.path, rec.Code, rec.Body)
        }
    }
}

func TestStartingAnAlreadyStartedSessionIs409(t *testing.T) {
    s := newTestServerWithGameDirector(t)
    id := createSession(t, s, `{"gameType":"edge_training","gameMode":"single_player","durationMs":600000,"targetEdges":5}`)
    if rec := postSession(t, s, id, "start", ""); rec.Code != http.StatusOK {
        t.Fatalf("first start: got %d", rec.Code)
    }
    if rec := postSession(t, s, id, "start", ""); rec.Code != http.StatusConflict {
        t.Errorf("second start: got %d, want 409 — a session must not silently double-start", rec.Code)
    }
}

func TestNoControlRouteTouchesTheEmergencyStop(t *testing.T) {
    s := newTestServerWithGameDirector(t)
    err := s.routes().Walk(func(r *mux.Route, _ *mux.Router, _ []*mux.Route) error {
        tpl, err := r.GetPathTemplate()
        if err != nil { return nil }
        if strings.Contains(strings.ToLower(tpl), "estop") ||
            strings.Contains(strings.ToLower(tpl), "emergency") {
            t.Errorf("route %q exists; the e-stop is a separate binary and must not be reachable over HTTP", tpl)
        }
        return nil
    })
    if err != nil { t.Fatalf("Walk: %v", err) }
}
```

Write `createSession(t, s, body) string` and `postSession(t, s, id, action, body) *httptest.ResponseRecorder` as helpers in `api/control_test.go`.

- [x] **Step 2: Run the tests to verify they fail**

Run: `go test ./api/ -run "TestStart|TestCreate|TestNoControl" -v`
Expected: FAIL — the routes return 404.

- [x] **Step 3: Implement the five handlers in `api/control.go`**

Map `GameDirector`'s returned errors to the status codes above; the plan fixes the codes, not the string matching. Decode bodies with `json.NewDecoder(r.Body).Decode(&v)` and treat `io.EOF` as the empty-body `400`.

- [x] **Step 4: Run the tests to verify they pass**

Run: `go test ./api/ -race -count=1 -v`
Expected: PASS.

- [x] **Step 5: Verify the whole suite and the Pi build**

Run: `go test ./... -race -count=1 && go vet ./... && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o /tmp/va-arm64 ./cmd/server/`
Expected: all packages ok, vet clean, arm64 binary built.

- [x] **Step 6: Commit**

```bash
git add api/control.go api/control_test.go api/server.go
git commit -m "feat(api): session control endpoints for create, start, pause, resume, end"
```

---

## Self-review notes

- **Spec coverage.** This plan implements the prerequisite named in `ui-port-design.md` §7 ("the API today is read-only... control endpoints do not exist yet and are a prerequisite for every button named here"). The PAUSE / HOLD / END buttons of §4.4 map to Task 4. §4.5 (no touchscreen emergency stop) is pinned by `TestNoControlRouteTouchesTheEmergencyStop`. The config layer, scale factor and UI port are out of scope by the Scope section and get their own plans.
- **Gap accepted.** HOLD has no `GameDirector` method. Task 4 ships `pause`/`resume`; the implementer should ledger HOLD as unresolved rather than invent a semantic for it.
