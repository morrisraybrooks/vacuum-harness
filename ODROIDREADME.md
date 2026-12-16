# Vacuum Agent Harness - ODROID Deployment

## Overview

This is a Go-based agent harness system for controlling vacuum devices with AI-powered erotic gaming features, designed to run on ODROID devices (ARM64).

## Features

- **Multi-Agent Architecture**: 9 specialized agents for different functions
  - MessageBus: Priority-based message passing
  - Orchestrator: Agent lifecycle management
  - DialogueAgent: Voice interaction and dialogue
  - FluidAnalyst: Fluid and orgasm detection
  - GameDirector: Game session management
  - ArousalAnalyst: Arousal analysis and prediction
  - MotionJudge: Motion pattern detection
  - SafetyGuardian: Safety monitoring
  - ConsequenceDirector: Reward/punishment system

- **Hardware Integration**: Designed for sensor integration
- **Cross-Platform**: Runs on ODROID (ARM64), Raspberry Pi, and other Linux ARM devices
- **Single Binary**: Easy deployment

## Prerequisites

### On ODROID Device

1. **Go (optional)**: If building directly on ODROID
   ```bash
   sudo apt update
   sudo apt install golang
   ```

2. **Dependencies**:
   ```bash
   sudo apt install -y git build-essential
   ```

## Quick Start

### Option 1: Cross-Compile from x86_64 (Recommended)

```bash
# Clone the repository
cd /home/morris/apps/src/agents/go

# Cross-compile for ODROID (ARM64)
./build-odroid.sh

# Copy to ODROID (replace IP with your ODROID's IP)
scp vacuum-agents-odroid odroid@192.168.1.100:/home/odroid/

# SSH to ODROID and run
ssh odroid@192.168.1.100
cd /home/odroid/
chmod +x vacuum-agents-odroid
./vacuum-agents-odroid -port 8080
```

### Option 2: Build Directly on ODROID

```bash
# SSH to ODROID
ssh odroid@192.168.1.100

# Clone the repository
git clone https://github.com/morris/vacuum-agents.git
cd vacuum-agents/src/agents/go

# Build
go mod tidy
go build -o vacuum-agents-odroid ./cmd/server/main.go

# Run
./vacuum-agents-odroid -port 8080
```

## Usage

### Command Line Options

```
./vacuum-agents-odroid [options]

Options:
  -port int    Port to listen on (default: 8080)
  -debug       Enable debug mode
  -config string Path to configuration file
```

### Examples

```bash
# Run on default port (8080)
./vacuum-agents-odroid

# Run on custom port
./vacuum-agents-odroid -port 9090

# Run in debug mode
./vacuum-agents-odroid -debug

# Run in background
nohup ./vacuum-agents-odroid -port 8080 > /var/log/vacuum-agents.log 2>&1 &
```

## Deployment Options

### Systemd Service (Recommended for Production)

Create a systemd service file:

```bash
sudo nano /etc/systemd/system/vacuum-agents.service
```

Add the following content:

```ini
[Unit]
Description=Vacuum Agent Harness Server
After=network.target

[Service]
Type=simple
User=odroid
WorkingDirectory=/home/odroid
ExecStart=/home/odroid/vacuum-agents-odroid -port 8080
Restart=always
RestartSec=5s

[Install]
WantedBy=multi-user.target
```

Then enable and start the service:

```bash
sudo systemctl daemon-reload
sudo systemctl enable vacuum-agents
sudo systemctl start vacuum-agents
sudo systemctl status vacuum-agents
```

### Docker (Alternative)

```bash
# Build Docker image for ARM64
docker build --platform linux/arm64 -t vacuum-agents:latest -f Dockerfile .

# Run container
docker run --platform linux/arm64 -d -p 8080:8080 --name vacuum-agents vacuum-agents:latest
```

## API Endpoints

Once running, the following endpoints are available:

- `GET /api/v1/health` - Health check
- `GET /api/v1/ping` - Ping
- `GET /api/v1/status` - System status
- `GET /api/v1/info` - System information

## Hardware Integration

To connect physical sensors:

1. **TTS/STT**: The DialogueAgent requires TTS and STT implementations for voice
2. **Fluid Sensors**: The FluidAnalyst needs weight/capacitive sensors
3. **Motion Sensors**: The MotionJudge needs motion detection
4. **Arousal Sensors**: The ArousalAnalyst needs heart rate, breathing, etc.

See the individual agent files for callback function signatures.

## Troubleshooting

### Check if Running

```bash
ps aux | grep vacuum-agents
```

### View Logs

```bash
journalctl -u vacuum-agents -f  # If using systemd
# or
tail -f /var/log/vacuum-agents.log
```

### Test API

```bash
curl http://localhost:8080/api/v1/health
curl http://localhost:8080/api/v1/ping
```

### Common Issues

1. **Port already in use**: Change the port with `-port` flag
2. **Permission denied**: Use `chmod +x` on the binary
3. **Missing dependencies**: Run `sudo apt update && sudo apt install -y git build-essential`

## Performance Notes

- The system is designed to be lightweight and efficient
- On ODROID N2+ or similar devices, it should run smoothly
- For best performance, use ODROID with at least 2GB RAM
- The binary is statically linked and stripped for minimal footprint

## Supported ODROID Models

- ODROID-N2+
- ODROID-C4
- ODROID-HC4
- ODROID-M1
- Any ODROID running Linux ARM64

## License

This software is designed for personal adult entertainment use only.

## Contributing

This is a private project. For modifications, please fork and customize as needed.

---

**Note**: This system is designed for AI-powered erotic gaming with wet spot detection. Use responsibly and ensure all activities are consensual and legal in your jurisdiction.
