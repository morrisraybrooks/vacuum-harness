# Makefile for Vacuum Agent Harness

# Project metadata
PROJECT := vacuum-agents
VERSION := 1.0.0
BINARY := $(PROJECT)

# Go parameters
GOCMD := go
GOBUILD := $(GOCMD) build
GOMOD := $(GOCMD) mod
GOCLEAN := $(GOCMD) clean
GOTEST := $(GOCMD) test
GOFMT := gofmt

# Build parameters
BUILD_FLAGS := -v
LDFLAGS := -s -w

# Platform targets
PLATFORM_LINUX_ARM64 := linux/arm64
PLATFORM_LINUX_AMD64 := linux/amd64
PLATFORM_DARWIN_ARM64 := darwin/arm64
PLATFORM_DARWIN_AMD64 := darwin/amd64

# Directories
SRC_DIR := .
CMD_DIR := cmd/server
BIN_DIR := bin
DIST_DIR := dist
DOCKER_DIR := .

# Build directory
BUILD_DIR ?= build

# Main entry point
MAIN_FILE := cmd/server/main.go

# Go module files
MOD_FILE := go.mod
SUM_FILE := go.sum

# Default build target
TARGET := $(BINARY)

.PHONY: all
all: build

.PHONY: build
build: $(BINARY)

.PHONY: $(BINARY)
$(BINARY): $(MOD_FILE) $(SUM_FILE) $(MAIN_FILE)
	@echo "Building $(TARGET)..."
	@mkdir -p $(BIN_DIR)
	$(GOBUILD) $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" -o $(BIN_DIR)/$(BINARY) $(MAIN_FILE)
	@echo "Build complete: $(BIN_DIR)/$(BINARY)"

.PHONY: run
run: build
	@echo "Running $(PROJECT)..."
	@$(BIN_DIR)/$(BINARY)

.PHONY: run-dev
run-dev:
	@echo "Running $(PROJECT) in development mode..."
	@$(GOCMD) run $(MAIN_FILE)

.PHONY: debug
debug:
	@echo "Running $(PROJECT) in debug mode..."
	@dlv debug $(MAIN_FILE)

# Cross-compilation targets

.PHONY: build-linux-arm64
build-linux-arm64:
	@echo "Building for Linux ARM64 (Raspberry Pi)..."
	@mkdir -p $(BUILD_DIR)/linux_arm64
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GOBUILD) $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/linux_arm64/$(BINARY) $(MAIN_FILE)
	@echo "Build complete: $(BUILD_DIR)/linux_arm64/$(BINARY)"

.PHONY: build-linux-amd64
build-linux-amd64:
	@echo "Building for Linux AMD64..."
	@mkdir -p $(BUILD_DIR)/linux_amd64
	GOOS=linux GOARCH=amd64 $(GOBUILD) $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/linux_amd64/$(BINARY) $(MAIN_FILE)
	@echo "Build complete: $(BUILD_DIR)/linux_amd64/$(BINARY)"

.PHONY: build-darwin-arm64
build-darwin-arm64:
	@echo "Building for macOS ARM64..."
	@mkdir -p $(BUILD_DIR)/darwin_arm64
	GOOS=darwin GOARCH=arm64 $(GOBUILD) $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/darwin_arm64/$(BINARY) $(MAIN_FILE)
	@echo "Build complete: $(BUILD_DIR)/darwin_arm64/$(BINARY)"

.PHONY: build-darwin-amd64
build-darwin-amd64:
	@echo "Building for macOS AMD64..."
	@mkdir -p $(BUILD_DIR)/darwin_amd64
	GOOS=darwin GOARCH=amd64 $(GOBUILD) $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/darwin_amd64/$(BINARY) $(MAIN_FILE)
	@echo "Build complete: $(BUILD_DIR)/darwin_amd64/$(BINARY)"

.PHONY: build-all
build-all: build-linux-arm64 build-linux-amd64 build-darwin-arm64 build-darwin-amd64
	@echo "All platform builds complete"

# Raspberry Pi specific targets

.PHONY: build-pi
build-pi: build-linux-arm64

.PHONY: deploy-pi
deploy-pi: build-linux-arm64
	@echo "Deploying to Raspberry Pi..."
	@if [ -z "$$PI_HOST" ]; then \
		echo "Error: PI_HOST environment variable not set"; \
		exit 1; \
	fi
	@scp $(BUILD_DIR)/linux_arm64/$(BINARY) pi@$$PI_HOST:/home/pi/$(PROJECT)/
	@echo "Deployed to Raspberry Pi"

.PHONY: run-pi
run-pi: build-linux-arm64
	@echo "Running on Raspberry Pi..."
	@GOOS=linux GOARCH=arm64 $(GOCMD) run $(MAIN_FILE)

# =============================================================================
# Emergency stop (Slice 0)
# =============================================================================
# The estop binary is deliberately separate from the agent harness: it must keep
# working when everything else is wedged.

ESTOP_BINARY := estop
ESTOP_MAIN := ./cmd/estop

.PHONY: build-estop
build-estop:
	@echo "Building $(ESTOP_BINARY) for Raspberry Pi 4 (linux/arm64)..."
	@mkdir -p $(BUILD_DIR)/linux_arm64
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GOBUILD) $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" \
		-o $(BUILD_DIR)/linux_arm64/$(ESTOP_BINARY) $(ESTOP_MAIN)
	@echo "Build complete: $(BUILD_DIR)/linux_arm64/$(ESTOP_BINARY)"

.PHONY: test-estop
test-estop:
	@echo "Testing the emergency stop..."
	$(GOTEST) -race ./estop/... ./hardware/... ./safety/limits/... ./cmd/estop/...

.PHONY: run-estop-sim
run-estop-sim:
	@echo "Running estop in simulation mode (no hardware)..."
	$(GOCMD) run $(ESTOP_MAIN) --simulate --socket /tmp/estop.sock

.PHONY: deploy-estop
deploy-estop: build-estop
	@echo "Deploying estop to the Pi..."
	@if [ -z "$$PI_HOST" ]; then \
		echo "Error: PI_HOST environment variable not set"; \
		exit 1; \
	fi
	@echo "WARNING: the C++ VacuumController must be stopped and disabled on the"
	@echo "target before starting estop. libgpiod line requests are exclusive."
	@scp $(BUILD_DIR)/linux_arm64/$(ESTOP_BINARY) pi@$$PI_HOST:/tmp/$(ESTOP_BINARY)
	@scp cmd/estop/estop.service pi@$$PI_HOST:/tmp/estop.service
	@echo "Copied. On the Pi, finish with:"
	@echo "  sudo install -m 0755 /tmp/estop /usr/local/bin/estop"
	@echo "  sudo install -m 0644 /tmp/estop.service /etc/systemd/system/estop.service"
	@echo "  sudo systemctl daemon-reload && sudo systemctl enable --now estop"

# Docker targets

.PHONY: docker-build
docker-build:
	@echo "Building Docker image..."
	@docker build -t $(PROJECT):$(VERSION) -t $(PROJECT):latest -f $(DOCKER_DIR)/Dockerfile .
	@echo "Docker image built"

.PHONY: docker-build-pi
docker-build-pi:
	@echo "Building Docker image for Raspberry Pi..."
	@docker build --platform $(PLATFORM_LINUX_ARM64) -t $(PROJECT):$(VERSION)-pi -t $(PROJECT):pi -f $(DOCKER_DIR)/Dockerfile .
	@echo "Docker image built for Raspberry Pi"

.PHONY: docker-run
docker-run: docker-build
	@echo "Running Docker container..."
	@docker run -it --rm -p 8080:8080 --name $(PROJECT) $(PROJECT):latest

.PHONY: docker-run-pi
docker-run-pi: docker-build-pi
	@echo "Running Docker container for Raspberry Pi..."
	@docker run --platform $(PLATFORM_LINUX_ARM64) -it --rm -p 8080:8080 --name $(PROJECT) $(PROJECT):pi

.PHONY: docker-push
docker-push: docker-build
	@echo "Pushing Docker image..."
	@docker push $(PROJECT):$(VERSION)
	@docker push $(PROJECT):latest
	@echo "Docker image pushed"

# Package targets

.PHONY: package
tarball := $(DIST_DIR)/$(PROJECT)-$(VERSION)-$(shell uname -s)-$(shell uname -m).tar.gz
package: build
	@echo "Creating package..."
	@mkdir -p $(DIST_DIR)
	@tar -czf $(tarball) -C $(BIN_DIR) $(BINARY)
	@echo "Package created: $(tarball)"

.PHONY: package-linux-arm64
package-linux-arm64: build-linux-arm64
	@echo "Creating package for Linux ARM64..."
	@mkdir -p $(DIST_DIR)
	@tar -czf $(DIST_DIR)/$(PROJECT)-$(VERSION)-linux-arm64.tar.gz -C $(BUILD_DIR)/linux_arm64 $(BINARY)
	@echo "Package created"

.PHONY: package-all
package-all: package-linux-arm64
	@echo "Creating all packages..."
	@tar -czf $(DIST_DIR)/$(PROJECT)-$(VERSION)-linux-amd64.tar.gz -C $(BUILD_DIR)/linux_amd64 $(BINARY)
	@tar -czf $(DIST_DIR)/$(PROJECT)-$(VERSION)-darwin-arm64.tar.gz -C $(BUILD_DIR)/darwin_arm64 $(BINARY)
	@tar -czf $(DIST_DIR)/$(PROJECT)-$(VERSION)-darwin-amd64.tar.gz -C $(BUILD_DIR)/darwin_amd64 $(BINARY)
	@echo "All packages created"

# Clean targets

.PHONY: clean
clean:
	@echo "Cleaning..."
	$(GOCLEAN)
	@rm -rf $(BIN_DIR)
	@rm -rf $(BUILD_DIR)
	@rm -rf $(DIST_DIR)
	@echo "Clean complete"

.PHONY: clean-all
clean-all: clean
	@echo "Cleaning all..."
	@rm -rf $(BINARY)
	@docker rmi -f $(PROJECT):$(VERSION) $(PROJECT):latest $(PROJECT):pi 2>/dev/null || true
	@echo "All clean"

# Test targets

.PHONY: test
test:
	@echo "Running tests..."
	$(GOTEST) -v ./...
	@echo "Tests complete"

.PHONY: test-coverage
test-coverage:
	@echo "Running tests with coverage..."
	$(GOTEST) -coverprofile=coverage.out ./...
	$(GOCMD) tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report generated: coverage.html"

.PHONY: lint
lint:
	@echo "Running linter..."
	@golangci-lint run ./... 2>/dev/null || echo "golangci-lint not installed, skipping"
	@$(GOFMT) -l .
	@echo "Lint complete"

.PHONY: format
format:
	@echo "Formatting code..."
	@$(GOFMT) -w .
	@echo "Code formatted"

# Dependency management

.PHONY: deps
deps:
	@echo "Downloading dependencies..."
	$(GOMOD) download
	@echo "Dependencies downloaded"

.PHONY: deps-update
deps-update:
	@echo "Updating dependencies..."
	$(GOMOD) tidy
	@echo "Dependencies updated"

# Release targets

.PHONY: release
release: build-all package-all docker-build docker-push
	@echo "Release $(VERSION) complete"

.PHONY: version
version:
	@echo "$(PROJECT) version $(VERSION)"

# Utility targets

.PHONY: info
info:
	@echo "Project: $(PROJECT)"
	@echo "Version: $(VERSION)"
	@echo "Go version: $(shell $(GOCMD) version)"
	@echo "Platform: $(shell uname -s -m)"

.PHONY: help
help:
	@echo "Makefile for $(PROJECT)"
	@echo ""
	@echo "Usage:"
	@echo "  make <target>"
	@echo ""
	@echo "Available targets:"
	@echo ""
	@echo "  Build:"
	@echo "    make build           - Build the application"
	@echo "    make run             - Build and run"
	@echo "    make run-dev         - Run in development mode"
	@echo "    make debug           - Run with debugger"
	@echo ""
	@echo "  Cross-compilation:"
	@echo "    make build-pi        - Build for Raspberry Pi (Linux ARM64)"
	@echo "    make build-all       - Build for all platforms"
	@echo ""
	@echo "  Docker:"
	@echo "    make docker-build   - Build Docker image"
	@echo "    make docker-build-pi - Build Docker image for Raspberry Pi"
	@echo "    make docker-run      - Run Docker container"
	@echo "    make docker-push     - Push Docker image"
	@echo ""
	@echo "  Emergency stop:"
	@echo "    make build-estop     - Build the e-stop binary for the Pi 4"
	@echo "    make test-estop      - Test the e-stop and hardware layer"
	@echo "    make run-estop-sim   - Run the e-stop against fakes, no hardware"
	@echo "    make deploy-estop    - Copy the e-stop to the Pi (requires PI_HOST)"
	@echo ""
	@echo "  Raspberry Pi:"
	@echo "    make deploy-pi       - Deploy to Raspberry Pi (requires PI_HOST)"
	@echo "    make run-pi          - Run for Raspberry Pi"
	@echo ""
	@echo "  Package:"
	@echo "    make package         - Create package for current platform"
	@echo "    make package-all     - Create packages for all platforms"
	@echo ""
	@echo "  Clean:"
	@echo "    make clean           - Clean build artifacts"
	@echo "    make clean-all       - Clean everything"
	@echo ""
	@echo "  Test:"
	@echo "    make test            - Run tests"
	@echo "    make test-coverage   - Run tests with coverage"
	@echo "    make lint            - Run linter"
	@echo "    make format          - Format code"
	@echo ""
	@echo "  Dependencies:"
	@echo "    make deps            - Download dependencies"
	@echo "    make deps-update     - Update dependencies"
	@echo ""
	@echo "  Release:"
	@echo "    make release         - Create full release"
	@echo "    make version         - Show version"
	@echo "    make info            - Show project info"

# Phony targets (to prevent conflicts with directories)
.PHONY: cmd/server/main.go

# ---------------------------------------------------------------- deploy ----
.PHONY: dist-pi
dist-pi:  ## Cross-compile chat+estop for a 64-bit Pi into dist/
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/chat  ./cmd/chat
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/estop ./cmd/estop
	@echo "built dist/chat and dist/estop (linux/arm64)"
	@ls -lh dist/chat dist/estop

.PHONY: dist-pi32
dist-pi32:  ## Same, for 32-bit Raspberry Pi OS (armv7)
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags="-s -w" -o dist/chat  ./cmd/chat
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags="-s -w" -o dist/estop ./cmd/estop
	@echo "built dist/chat and dist/estop (linux/arm, v7)"
