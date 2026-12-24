# Vacuum Agent System - Go Implementation

A **Go-based agent harness** for the vacuum controller system, designed to run on Raspberry Pi. This provides an AI-powered erotic gaming system with autonomous agents that can detect motion, analyze fluid dynamics, manage dialogue, and apply consequences.

## Hardware status

What actually drives pins today, and what does not:

| Capability | Status |
|---|---|
| Full-vent safe state (`SafeState`) | Real. GPIO, exclusive line claims. |
| Pump amplitude (`SetIntensity`, `Pulse`) | Real. Hardware PWM on pin 18 plus the L293D enable pin. |
| TENS amplitude | **Not implemented.** Returns `ErrNotImplemented`; drives no pins. |
| Urethral amplitude | **Not implemented.** Returns `ErrNotImplemented`; drives no pins. |
| Pulser channel (pin 15) | **Not implemented.** `Pulse` works the pump instead. |
| Pressure reading (MCP3008 over SPI) | Real. Three channels; a railed channel reads as a fault, never a low pressure. |
| Session pressure supervision | Real. Backs the pump off at 60 mmHg, vents and stops at 70. |

**The live path has never run on hardware.** There is no GPIO chip and no PWM
peripheral on the machine this was developed on, so every hardware binding is
exercised against fakes only. Treat the first run on a real controller as
untested code.

Pump amplitude additionally requires `dtoverlay=pwm` in `/boot/config.txt` and
is **Raspberry Pi only** — `pwmchip` numbering and BCM pin numbers do not
carry to the ODROID target described in `ODROIDREADME.md`.

Hardware is dry-run unless `HARDWARE_LIVE` is set *and* both the GPIO chip and
the PWM channel open. If either is missing the process logs loudly and falls
back to dry-run; it never reports itself live when it is not.

**A killed process cannot vent itself.** `cmd/chat` vents on every exit path it
can reach — a returned error, SIGINT, SIGTERM — but nothing in-process runs on
SIGKILL, a panic, or the OOM killer. That matters because an exported sysfs PWM
channel keeps producing its duty cycle after the process is gone, so a killed
chat process can leave the pump running. The cover for that is
`ExecStopPost=/usr/local/bin/estop -vent-once` on the unit, which systemd runs
on every stop including a kill. Both units in this repo carry it. Running the
binary outside systemd has no such cover.

A live chat session now supervises its own vacuum pressure. It reads all three
pressure channels at 20 Hz and acts without waiting for a model call: the pump
is cut to zero at `warning_threshold_mmhg` (60), and the session vents through
`SafeState()` and ends at `max_pressure_mmhg` (70). A climb faster than
10 mmHg/s, a channel pinned at the sensor rail, or three consecutive
unreadable samples go straight to stopping. A live session refuses to start at
all if no pressure channel can be read.

78 mmHg stays `cmd/estop`'s own trip. The MCP3008 front end rails at about
78.8 mmHg, so a session-level threshold up there would be deciding on readings
from a saturated sensor.

What has **not** changed: `cmd/estop` still claims every output line
exclusively, so it and a live chat session still cannot run at the same time,
and the physical e-stop button is therefore not armed during a session. Making
one process own every line and the sensor is the next piece of work, and needs
the board present to validate.

None of the pressure figures have been checked against a gauge. Every mmHg in
this repository rests on a conversion that no one has verified on hardware.

## Overview

This is a **complete rewrite in Go** of the agent system, optimized for:

- **Raspberry Pi deployment** - Lightweight, efficient, cross-compilable
- **Concurrency** - Native Go goroutines and channels for high-performance message passing
- **Simplicity** - Cleaner architecture than C++/Qt with fewer dependencies
- **REST API** - HTTP interface for remote management
- **WebSocket** - Real-time updates and control

## Features

### Core Architecture

- **Message Bus** - Priority-based message passing between agents
- **Agent Framework** - Base agent class with lifecycle management
- **Orchestrator** - Central agent management (start/stop/pause/resume)
- **Knowledge Graph** - SQLite-based persistent storage for game data

### Agent Types

Seven of the eight are built and registered with the orchestrator in
`cmd/server/main.go`. "Built" means the code exists, compiles and is wired in;
it does not mean it has been exercised against hardware, which nothing in this
repository has.

| Agent | Purpose | Status | Where |
|-------|---------|--------|-------|
| **ConsequenceDirector** | Intelligent reward/punishment decisions | Built, tested | `game/consequencedirector.go` |
| **MotionJudge** | Motion pattern detection and violation identification | Built, tested | `motion/motionjudge.go` |
| **DialogueAgent** | Voice interaction and dialogue management | Built, **no tests** | `dialogue/dialogueagent.go` |
| **FluidAnalyst** | Ejaculation/fluid detection with volume estimation | Built, **no tests** | `fluid/fluidanalyst.go` |
| **SafetyGuardian** | Critical safety monitoring with veto power | Built, tested | `safety/safetyguardian.go` |
| **GameDirector** | Master game coordinator | Built, tested | `game/gamedirector.go` |
| **ArousalAnalyst** | Intelligent arousal detection and prediction | Built, tested | `game/arousalanalyst.go` |
| **SystemMonitor** | Agent liveness, bus health and host vitals | Built, tested | `monitoring/systemmonitor.go` |

All eight agents are built, tested and registered by `cmd/server`.

`SystemMonitor` watches the thing this system actually gets wrong: silence.
A deadlocked agent does not crash and does not log — it stops answering while
holding a lock, and everything that touches it stops too. A message bus that
delivers to nobody looks exactly like a quiet session. Neither shows up in a
CPU graph. So the monitor pings every agent, times the reply, and names the
ones that have gone quiet; it also reports bus throughput and dropped
messages, and host vitals (CPU temperature, memory, disk, load). Every host
reading carries an "available" flag, because a missing sensor must read as
unknown and never as a very cold CPU or a full disk.

Every package in the repository has tests, and the suite is green under the
race detector.

### Psychological Profiles

The system supports multiple AI personalities:

- **Strict Dominant** - Immediate, consistent consequences with high discipline
- **Teasing Dominant** - Delayed, unpredictable consequences with playful punishment
- **Nurturing Dominant** - Gentle corrections with positive reinforcement
- **Sadistic** - Maximum intensity, minimum mercy
- **Adaptive** - Learns and matches user preferences over time

### Consequence System

**Reward Types:**
- Bonus XP/points
- Intensity decrease
- Pleasure burst patterns
- Pattern unlocks
- Game unlocks
- Audio praise

**Punishment Types:**
- TENS electric shocks
- Intensity increase
- Denial time extension
- Pattern switching (disruption)
- Audio warnings
- Haptic feedback pulses

**Timing Strategies:**
- Immediate - Instant feedback
- Delayed - Fixed delay before execution
- Randomized - Random delay within range
- Progressive - Increasing delays over time
- Conditional - Delay based on probability

## Quick Start

### Prerequisites

- **Go 1.21+**
- **Git**
- **SQLite3** (included in Go via `github.com/mattn/go-sqlite3`)

### Installation

```bash
# Clone the repository
cd /home/morris/apps/src/agents/go

# Download dependencies
go mod download

# Build for your platform
make build

# Or build for Raspberry Pi
make build-pi

# Run the system
./bin/vacuum-agents
```

### Cross-Compilation for Raspberry Pi

```bash
# Build for Raspberry Pi (ARM7)
make build-pi

# The binary will be in: /home/morris/apps/bin/pi/vacuum-agents

# Copy to Raspberry Pi
scp /home/morris/apps/bin/pi/vacuum-agents pi@raspberrypi.local:/usr/local/bin/

# Make executable
ssh pi@raspberrypi.local "chmod +x /usr/local/bin/vacuum-agents"
```

### Using Makefile

```bash
# Build all platforms
make build-all

# Build for current platform
make build

# Run tests
make test

# Format code
make fmt

# Clean up
make clean

# Install dependencies
make deps
```

## Configuration

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | 8080 | HTTP server port |
| `DATABASE_PATH` | `~/.vacuum/agents.db` | SQLite database path |
| `LOG_LEVEL` | `info` | Log level (debug, info, warning, error) |
| `ENVIRONMENT` | `development` | Environment mode |

### Configuration File (Optional)

Create a `config.json` file:

```json
{
  "httpPort": 8080,
  "databasePath": "/var/lib/vacuum/agents.db",
  "messageBus": {
    "maxQueueSize": 1000,
    "processRateMs": 10
  },
  "agents": {
    "consequenceDirector": {
      "enabled": true,
      "autoStart": true,
      "psychologicalStyle": "adaptive"
    },
    "motionJudge": {
      "enabled": true,
      "autoStart": true,
      "samplingRateHz": 100
    }
  }
}
```

## Project Structure

```
src/agents/go/
├── go.mod                    # Go module definition
├── go.sum                    # Dependency checksums
├── Makefile                  # Build makefile
├── README.md                 # This file
├── main.go                   # Entry point
│
├── core/                     # Core framework
│   ├── types.go              # Core types (MessageType, AgentState, etc.)
│   ├── messagebus.go         # Message bus implementation
│   ├── agent.go              # Base agent class
│   └── orchestrator.go       # Agent orchestrator
│
├── knowledge/                # Knowledge graph
│   └── graph.go              # SQLite-based graph storage
│
├── game/                     # Game-related agents
│   └── consequencedirector.go # Consequence decision engine
│
├── safety/                   # Safety agents
│   └── safetyguardian.go      # Safety monitoring
│
├── motion/                   # Motion detection
│   └── motionjudge.go         # Motion analysis
│
├── dialogue/                 # Voice and dialogue
│   └── dialogueagent.go       # Dialogue management
│
├── fluid/                    # Fluid detection
│   └── fluidanalyst.go        # Fluid analysis
│
├── monitoring/               # System monitoring
│   ├── systemmonitor.go       # Agent liveness watchdog
│   └── vitals.go              # Host readings from /sys and /proc
│
├── cmd/
│   └── server/
│       └── main.go           # Server entry point (if separate)
│
└── api/                      # HTTP API handlers (planned)
    └── handlers.go
```

## API Reference

### HTTP API

#### Health Check

```
GET /health
```

Response:
```json
{
  "status": "ok",
  "timestamp": "2024-01-15T10:30:00Z"
}
```

#### Agent Management

```
GET /api/agents          # List all agents
POST /api/agents/start    # Start all agents
POST /api/agents/stop     # Stop all agents
POST /api/agents/{id}/start  # Start specific agent
POST /api/agents/{id}/stop   # Stop specific agent
GET /api/agents/{id}        # Get agent status
```

#### Message Bus Stats

```
GET /api/messagebus
```

Response:
```json
{
  "messagesSent": 1000,
  "messagesReceived": 950,
  "messagesDropped": 50,
  "queueSizes": {
    "agent1": 10,
    "agent2": 5
  }
}
```

#### Knowledge Graph

```
GET /api/knowledge          # Get knowledge graph stats
GET /api/knowledge/nodes    # List nodes
GET /api/knowledge/edges    # List edges
POST /api/knowledge/events  # Add event
```

### WebSocket API

Connect to `ws://localhost:8080/ws` for real-time updates.

**Message Types:**

```json
// Subscribe to events
{"type": "subscribe", "events": ["agent_status", "consequence", "motion"]}

// Agent status update
{"type": "agent_status", "agentId": "consequence_director", "state": "running"}

// Consequence applied
{"type": "consequence", "action": "tens_shock", "intensity": 0.5, "durationMs": 500}

// Motion violation
{"type": "motion_violation", "severity": "high", "count": 3}
```

## Usage Examples

### Starting the System

```go
package main

import (
    "github.com/morris/vacuum-agents/core"
    "github.com/morris/vacuum-agents/game"
)

func main() {
    // Create message bus
    bus := core.NewMessageBus(core.DefaultMessageBusConfig())
    defer bus.Stop()
    
    // Create agents
    consequenceDirector := game.NewConsequenceDirectorAgent()
    
    // Set hardware callbacks (optional - for actual hardware control)
    consequenceDirector.SetHardwareCallbacks(
        func(intensity, durationMs float64) bool {
            // Apply TENS shock
            return true
        },
        func(delta float64) bool {
            // Change intensity
            return true
        },
        func(seconds int) bool {
            // Extend time
            return true
        },
        func(patternID string) bool {
            // Switch pattern
            return true
        },
        func(contentID string) bool {
            // Unlock content
            return true
        },
        func(message string) bool {
            // Play audio
            return true
        },
        func(intensity, durationMs float64) bool {
            // Haptic feedback
            return true
        },
    )
    
    // Set message bus
    consequenceDirector.SetMessageBus(bus)
    
    // Initialize
    consequenceDirector.Initialize(core.DefaultAgentConfig(
        "consequence_director",
        "Consequence Director",
        "Makes intelligent decisions",
    ))
    
    // Start
    consequenceDirector.Start()
    
    // Send a test message
    msg := core.NewAgentMessage(core.MessageMotionViolation, "test").
        WithPayload(map[string]interface{}{
            "violationCount": 3,
            "severity": "high",
        })
    bus.Send(msg)
    
    // Wait for shutdown
    select {}
}
```

### Creating a Custom Agent

```go
package myagents

import (
    "github.com/morris/vacuum-agents/core"
)

// MyCustomAgent is a custom agent
type MyCustomAgent struct {
    *core.BaseAgent
}

// NewMyCustomAgent creates a new custom agent
func NewMyCustomAgent() *MyCustomAgent {
    agent := &MyCustomAgent{
        BaseAgent: core.NewBaseAgent(
            "my_custom_agent",
            "My Custom Agent",
            "Does something custom",
        ),
    }
    
    // Set up message handlers
    agent.OnMessage(core.MessagePing, func(msg *core.AgentMessage) {
        // Handle ping
        agent.LogInfo("Received ping")
        
        // Send pong
        pong := core.NewAgentMessage(core.MessagePong, agent.GetID())
        agent.SendMessage(pong)
    })
    
    return agent
}

// Initialize custom initialization
func (a *MyCustomAgent) Initialize(config core.AgentConfig) error {
    if err := a.BaseAgent.Initialize(config); err != nil {
        return err
    }
    
    // Custom initialization
    a.LogInfo("Custom agent initialized")
    
    return nil
}

// Start custom start
func (a *MyCustomAgent) Start() error {
    if err := a.BaseAgent.Start(); err != nil {
        return err
    }
    
    // Custom start logic
    go func() {
        // Do background work
    }()
    
    return nil
}
```

## Agent Development

### Agent Interface

All agents must implement the `core.Agent` interface:

```go
type Agent interface {
    // Lifecycle
    Initialize(config AgentConfig) error
    Start() error
    Stop() error
    Pause() error
    Resume() error
    
    // State
    GetID() string
    GetName() string
    GetDescription() string
    GetState() AgentState
    GetPriority() AgentPriority
    GetCapabilities() AgentCapabilities
    
    // Message handling
    GetMessageBus() *MessageBus
    SetMessageBus(bus *MessageBus)
    HandleMessage(msg *AgentMessage)
    SendMessage(msg *AgentMessage) error
    
    // Configuration
    GetConfig() AgentConfig
    SetConfig(config AgentConfig)
}
```

### Base Agent

Use `core.BaseAgent` for common functionality:

```go
type MyAgent struct {
    *core.BaseAgent
}

func NewMyAgent() *MyAgent {
    return &MyAgent{
        BaseAgent: core.NewBaseAgent("my_agent", "My Agent", "Description"),
    }
}

func (a *MyAgent) Initialize(config core.AgentConfig) error {
    // Call base initialize
    if err := a.BaseAgent.Initialize(config); err != nil {
        return err
    }
    
    // Set up message handlers
    a.OnMessage(core.MessageType("my_message"), a.handleMyMessage)
    a.OnDefault(a.handleDefaultMessage)
    
    return nil
}

func (a *MyAgent) handleMyMessage(msg *core.AgentMessage) {
    // Handle the message
    a.LogInfo("Received my message")
}

func (a *MyAgent) handleDefaultMessage(msg *core.AgentMessage) {
    // Handle all other messages
    a.LogDebug(fmt.Sprintf("Received: %s", msg.Type))
}
```

### Message Bus Usage

```go
// Send a message to a specific agent
msg := core.NewAgentMessage(core.MessageType("test"), "sender").
    WithReceiver("receiver_agent").
    WithPayload(map[string]interface{}{"key": "value"}).
    WithPriority(core.PriorityHigh)
bus.Send(msg)

// Broadcast a message to all agents
msg := core.NewAgentMessage(core.MessageType("broadcast"), "sender").
    WithPayload(map[string]interface{}{"alert": "All agents"})
bus.Broadcast(msg)

// Send to agents that handle a specific message type
bus.SendToType(core.MessageType("test"), payload, "sender")

// Subscribe to message types
bus.Subscribe("my_agent", core.MessageType("test"))

// Subscribe to all messages (wildcard)
bus.SubscribeAll("my_agent")
```

## Knowledge Graph Usage

```go
// Create knowledge graph
kg, err := knowledge.NewKnowledgeGraph(knowledge.DefaultKnowledgeGraphConfig("agents.db"))
if err != nil {
    log.Fatal(err)
}
defer kg.Close()

// Add nodes
user := knowledge.NewNode(knowledge.NodeTypeUser, "user_1", "John Doe")
user.SetData("tier", "premium")
user.SetData("joined", time.Now().Format(time.RFC3339))
kg.AddNode(user)

game := knowledge.NewNode(knowledge.NodeTypeGame, "game_1", "Edge Training")
game.SetData("type", "edge_training")
game.SetData("difficulty", "hard")
kg.AddNode(game)

// Add edges (relationships)
edge := knowledge.NewEdge("user_1", "game_1", knowledge.EdgeTypePlays)
edge.SetData("score", 95)
edge.SetData("completed", true)
kg.AddEdge(edge)

// Add events
kg.AddEvent("game", "started", map[string]interface{}{
    "gameId": "game_1",
    "userId": "user_1",
    "timestamp": time.Now().Unix(),
})

// Query
nodes := kg.GetNodesByType(knowledge.NodeTypeGame)
edges := kg.GetEdgesBySource("user_1")
events, _ := kg.GetEventsByCategory("game", 10)

// Statistics
stats := kg.GetStats()
```

## Deployment

### Systemd Service (Raspberry Pi)

Create `/etc/systemd/system/vacuum-agents.service`:

```ini
[Unit]
Description=Vacuum Agent System
After=network.target

[Service]
Type=simple
ExecStart=/usr/local/bin/vacuum-agents
Restart=always
RestartSec=5
Environment=ENVIRONMENT=production
Environment=DATABASE_PATH=/var/lib/vacuum/agents.db

[Install]
WantedBy=multi-user.target
```

Then:

```bash
# Reload systemd
sudo systemctl daemon-reload

# Enable service (start on boot)
sudo systemctl enable vacuum-agents

# Start service
sudo systemctl start vacuum-agents

# Check status
sudo systemctl status vacuum-agents

# View logs
journalctl -u vacuum-agents -f
```

### Docker

```dockerfile
# Dockerfile
FROM golang:1.21-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o vacuum-agents -v ./cmd/server

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/vacuum-agents .
COPY --from=builder /app/config.json .

EXPOSE 8080
CMD ["./vacuum-agents"]
```

Build and run:

```bash
# Build
docker build -t vacuum-agents:latest .

# Run
docker run -p 8080:8080 -v /path/to/data:/app/data vacuum-agents:latest
```

## Monitoring

### Logs

```bash
# View application logs
journalctl -u vacuum-agents -f

# With filters
journalctl -u vacuum-agents --since "1 hour ago"
journalctl -u vacuum-agents | grep "ERROR"
```

### Metrics

```bash
# Get agent status
curl http://localhost:8080/api/agents

# Get message bus stats
curl http://localhost:8080/api/messagebus

# Get knowledge graph stats
curl http://localhost:8080/api/knowledge
```

### Prometheus Integration (Future)

```go
// Import prometheus client
import "github.com/prometheus/client_golang/prometheus"

// Register metrics
var (
    messagesSent = prometheus.NewCounter(prometheus.CounterOpts{
        Name: "vacuum_agent_messages_sent_total",
        Help: "Total messages sent",
    })
    agentsRunning = prometheus.NewGauge(prometheus.GaugeOpts{
        Name: "vacuum_agent_agents_running",
        Help: "Number of running agents",
    })
)

func init() {
    prometheus.MustRegister(messagesSent)
    prometheus.MustRegister(agentsRunning)
}
```

## Troubleshooting

### Common Issues

1. **Database permission denied**
   ```bash
   mkdir -p /var/lib/vacuum
   chown pi:pi /var/lib/vacuum
   ```

2. **Port already in use**
   ```bash
   lsof -i :8080
   kill -9 <PID>
   ```

3. **Missing dependencies**
   ```bash
   go mod download
   go mod tidy
   ```

4. **SQLite3 driver issues**
   ```bash
   # On Raspberry Pi, you may need CGO
   export CGO_ENABLED=1
   go build
   ```

5. **Cross-compilation issues**
   ```bash
   # Install gcc for ARM
   sudo apt-get install gcc-arm-linux-gnueabihf
   ```

### Debug Mode

```bash
# Run with debug logging
LOG_LEVEL=debug ./vacuum-agents

# Or in development mode
ENVIRONMENT=development ./vacuum-agents
```

## Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Run tests: `make test`
5. Format code: `make fmt`
6. Submit a pull request

## License

This software is part of the vacuum controller system. License terms are the same as the parent project.

## Support

For issues, questions, or feature requests:
- Open an issue on the repository
- Check the logs for errors
- Verify dependencies are installed
- Ensure hardware is properly connected
