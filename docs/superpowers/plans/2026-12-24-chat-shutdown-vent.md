# Chat Shutdown Vent Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make `cmd/chat` actually vent and release the machine when it exits, on every path it can exit by.

**Architecture:** `main()` becomes a thin wrapper over `run() error`, so deferred cleanup runs before any fatal exit. Shutdown is driven by a `signal.NotifyContext` the way `cmd/estop`, `cmd/server` and the root `main.go` already do it, and the HTTP server gets a graceful `Shutdown`. Cleanup is extracted so a test can observe that it ran.

**Tech Stack:** Go 1.21, stdlib only (`os/signal`, `net/http`, `context`).

**Spec:** none — this is a defect fix, not a feature. The defect, its proof, and its blast radius are in the Context section below.

## Context: the defect

`cmd/chat/main.go:43` is `defer cleanup()`, where `cleanup` vents the
machine and releases the GPIO lines. `cmd/chat/main.go:66` is
`log.Fatal(http.ListenAndServe(addr, mux))`.

`log.Fatal` calls `os.Exit(1)`, and `os.Exit` does not run deferred
functions. Demonstrated:

```
--- normal return ---
2026/12/24 02:52:52 normal return
2026/12/24 02:52:52 CLEANUP RAN (vent + release)
--- log.Fatal, as cmd/chat line 66 ---
2026/12/24 02:52:52 server error
exit status 1
```

The cleanup line never prints. Its own comment says "Vent and release on
shutdown"; it does neither.

There is also no signal handling at all. `cmd/chat` is the only entry
point in the repo without `signal.NotifyContext`:

| Entry point | signal.Notify | log.Fatal |
|---|---|---|
| `cmd/chat/main.go` | **0** | 2 |
| `cmd/estop/main.go` | 1 | 2 |
| `cmd/server/main.go` | 1 | 2 |
| `main.go` | 1 | 2 |

So in `HARDWARE_LIVE` mode today, Ctrl-C and any `ListenAndServe` error
both exit with the machine never vented.

**Why this is worth fixing before the PWM layer, not after:** GPIO lines
are released by the kernel when the process dies, but an exported sysfs
PWM channel is not — it keeps producing its duty cycle after the process
is gone. Once `SetIntensity` drives real duty, "chat exited without
venting" becomes "the pump is still running and nothing owns it."

## Global Constraints

- Go 1.21. Standard library only; no new dependencies.
- Follow the existing shutdown pattern in `cmd/estop/main.go:88`:
  `signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)`.
- Cleanup must remain a no-op (`noCleanup`) when the executor is dry-run,
  including the "live requested, no GPIO" fallback. Do not make dry-run
  mode depend on a machine existing.
- Never swallow a vent error on shutdown: log it. A failed vent is the one
  thing an operator must see in the log.
- Do not change `selectExecutor`'s fallback behaviour or its log lines.

## Review Focus

Failure modes this fix must not get wrong, each pinned to a test below:

1. **Fatal exit still vents.** A `ListenAndServe` error (port in use) must vent before the process dies — the original bug, in the path that is not a signal. Task 1.
2. **SIGTERM vents, not just SIGINT.** systemd sends SIGTERM; an operator sends Ctrl-C. Both must vent. Task 2.
3. **Cleanup runs exactly once.** A signal arriving while a fatal error is already unwinding must not vent twice or race two `Close()` calls on the same lines. Task 2.
4. **A vent that fails is reported.** `SafeState()` returning an error on shutdown must reach the log, not be dropped by `_ =`. Task 1.
5. **Dry-run exits cleanly.** With no hardware the shutdown path must not panic on a nil machine or block waiting on one. Task 1.

---

### Task 1: `run()` returns instead of exiting, and cleanup is observable

**Files:**
- Modify: `cmd/chat/main.go:20-67` (split `main` into `main` + `run`)
- Test: `cmd/chat/shutdown_test.go` (create)

**Interfaces:**
- Produces: `func run(ctx context.Context) error` — builds the server, serves
  until `ctx` is done or serving fails, and runs cleanup before returning.
  `main` becomes `if err := run(ctx); err != nil { log.Fatal(err) }`.
- Produces: `func serve(ctx context.Context, srv *http.Server) error` — runs
  `srv.ListenAndServe()`, returns nil on `ctx` cancellation after a graceful
  `Shutdown`, returns the listen error otherwise. `http.ErrServerClosed` is
  not an error.
- Consumes: `selectExecutor() (func() harness.Executor, string, func())`,
  unchanged.

- [ ] **Step 1: Write the failing tests**

```go
// cmd/chat/shutdown_test.go
func TestServeReturnsNilOnContextCancel(t *testing.T) {
	srv := &http.Server{Addr: "127.0.0.1:0", Handler: http.NewServeMux()}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	if err := serve(ctx, srv); err != nil {
		t.Fatalf("serve on cancel = %v, want nil", err)
	}
}

func TestServeReturnsListenError(t *testing.T) {
	// Hold the port so ListenAndServe must fail.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	defer ln.Close()
	srv := &http.Server{Addr: ln.Addr().String(), Handler: http.NewServeMux()}
	if err := serve(context.Background(), srv); err == nil {
		t.Fatal("serve on busy port = nil, want error")
	}
}

func TestCleanupRunsWhenServeFails(t *testing.T) {
	var ran int32
	cleanup := func() { atomic.AddInt32(&ran, 1) }
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	err := serveWithCleanup(context.Background(),
		&http.Server{Addr: ln.Addr().String(), Handler: http.NewServeMux()}, cleanup)
	if err == nil { t.Fatal("want serve error") }
	if got := atomic.LoadInt32(&ran); got != 1 {
		t.Fatalf("cleanup ran %d times, want 1", got)
	}
}

func TestCleanupRunsOnceOnCancel(t *testing.T) {
	var ran int32
	cleanup := func() { atomic.AddInt32(&ran, 1) }
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	if err := serveWithCleanup(ctx,
		&http.Server{Addr: "127.0.0.1:0", Handler: http.NewServeMux()}, cleanup); err != nil {
		t.Fatalf("serveWithCleanup = %v, want nil", err)
	}
	if got := atomic.LoadInt32(&ran); got != 1 {
		t.Fatalf("cleanup ran %d times, want 1", got)
	}
}
```

Covers Review Focus 1, 3 and 5 (the dry-run case is `cleanup` as a plain
closure with no machine behind it, which is what `noCleanup` is).

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./cmd/chat/ -run 'TestServe|TestCleanup' -v`
Expected: FAIL — `undefined: serve`, `undefined: serveWithCleanup`.

- [ ] **Step 3: Implement `serve` and `serveWithCleanup` in `cmd/chat/main.go`**

`serve` runs `srv.ListenAndServe()` in a goroutine and selects on it against
`ctx.Done()`; on cancellation it calls `srv.Shutdown` with a bounded context
(use 5s) and returns nil. `http.ErrServerClosed` maps to nil.

`serveWithCleanup(ctx, srv, cleanup)` wraps `serve` with
`defer cleanup()` — a deferred call in a function that *returns* does run,
which is the whole point of the fix. Guard it with `sync.Once` so Task 2's
signal path cannot double-run it.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./cmd/chat/ -run 'TestServe|TestCleanup' -v -race`
Expected: PASS, no race.

- [ ] **Step 5: Reshape `main` and report vent errors**

Split `main` into `main` + `run(ctx)`. `run` does everything `main` does
today, ending in `serveWithCleanup`. `main` is `if err := run(context.Background()); err != nil { log.Fatal(err) }` —
plain `Background()` for now; Task 2 replaces it with the signal context,
which is what Task 2's test drives.

In `selectExecutor`'s cleanup closure, replace `_ = m.SafeState()` with a
logged error (Review Focus 4); keep `_ = m.Close()` logged the same way.

- [ ] **Step 6: Verify the whole package still builds and passes**

Run: `go build ./... && go test ./cmd/chat/ -v -race`
Expected: build exit 0, tests PASS.

- [ ] **Step 7: Commit**

```bash
git add cmd/chat/main.go cmd/chat/shutdown_test.go
git commit -m "fix(chat): vent on every exit path, not just the one that never ran

defer cleanup() sat above log.Fatal(ListenAndServe(...)); log.Fatal calls
os.Exit, which does not run deferred functions, so the vent-and-release
the comment promised never happened. Serving moves into a function that
returns, so its defer fires, and the vent error is logged instead of
discarded."
```

---

### Task 2: Signal handling, matching the rest of the repo

**Files:**
- Modify: `cmd/chat/main.go` (`main`, from Task 1)
- Test: `cmd/chat/shutdown_test.go` (extend)

**Interfaces:**
- Consumes: `run(ctx context.Context) error` and `serveWithCleanup` from Task 1.

- [ ] **Step 1: Write the failing test**

```go
func TestSignalTriggersCleanup(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			var ran int32
			ctx, stop := signal.NotifyContext(context.Background(), sig)
			defer stop()
			done := make(chan error, 1)
			go func() {
				done <- serveWithCleanup(ctx,
					&http.Server{Addr: "127.0.0.1:0", Handler: http.NewServeMux()},
					func() { atomic.AddInt32(&ran, 1) })
			}()
			time.Sleep(50 * time.Millisecond)
			if err := syscall.Kill(os.Getpid(), sig); err != nil { t.Fatal(err) }
			select {
			case err := <-done:
				if err != nil { t.Fatalf("serveWithCleanup = %v, want nil", err) }
			case <-time.After(5 * time.Second):
				t.Fatal("serveWithCleanup did not return after signal")
			}
			if got := atomic.LoadInt32(&ran); got != 1 {
				t.Fatalf("cleanup ran %d times, want 1", got)
			}
		})
	}
}
```

Covers Review Focus 2.

- [ ] **Step 2: Run it to verify it fails**

Run: `go test ./cmd/chat/ -run TestSignalTriggersCleanup -v`
Expected: FAIL — the signal is delivered but nothing cancels the context,
so `serveWithCleanup` never returns and the test hits its 5s timeout.

- [ ] **Step 3: Wire the signal context in `main`**

Replace `context.Background()` in `main` with:

```go
ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
defer stop()
```

and pass `ctx` to `run`.

- [ ] **Step 4: Run it to verify it passes**

Run: `go test ./cmd/chat/ -run TestSignalTriggersCleanup -v -race`
Expected: PASS for both SIGINT and SIGTERM.

- [ ] **Step 5: Full verification**

Run: `go build ./... && go test ./... -race`
Expected: build exit 0; every package ok.

- [ ] **Step 6: Commit**

```bash
git add cmd/chat/main.go cmd/chat/shutdown_test.go
git commit -m "fix(chat): handle SIGINT and SIGTERM like every other entry point

cmd/chat was the only command in the repo with no signal.NotifyContext,
so Ctrl-C and systemd's SIGTERM both killed it without venting."
```

---

## Out of scope, and why

**`kill -9` and a crashed process still cannot vent.** No in-process fix
reaches that. It needs `ExecStopPost=` on the systemd unit invoking
`cmd/estop`, which is a deployment change, not a code change. Worth doing
before hardware exists; not part of this plan.

## Blocked: the three errors this plan does not fix

These came out of the design review and need a decision from Morris before
they can be planned. Each would change what gets built.

1. **The PWM layer as designed ships inert.** Nothing in the repo ever sets
   `PinPumpEnable` High — the only `gpio.High` writes in `hardware/actuator`
   are the three vent solenoids. With enable Low the L293D outputs are off
   whatever duty the peripheral produces, which is the design's own safety
   argument. So duty alone moves no air. **Needs:** whether `SetIntensity`
   raises enable itself, and the ordering rule if so.
2. **`cmd/estop` loses a safe-state step.** `cmd/estop/main.go:126` calls
   `actuator.New(s.chip)` and claims every output pin including 18. Removing
   18 from `outputPins` silently drops pump-PWM-zeroing from the one process
   whose whole job is the safe state. **Needs:** whether estop also claims
   the PWM channel, or relies on enable-low alone.
3. **sysfs PWM has no cross-process exclusivity.** libgpiod refuses a second
   claim in the kernel; `/sys/class/pwm` lets `cmd/chat` and `cmd/estop` both
   write `duty_cycle` with no error. That breaks the repo's one-owner rule
   for the line that sets pump power. **Needs:** whether an already-exported
   channel means "adopt it" or "fail and fall back to dry-run".

A fourth, which is mine to settle and is recorded here so it is not lost:
`Pulse` must not restore a pre-pulse duty after an intervening vent, and its
sleep must stay outside the actuator's mutex so a safeword's `SafeState` is
not blocked for the pulse duration.
