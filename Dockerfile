# Dockerfile for Vacuum Agent Harness
# Multi-stage build for smaller final image

# Build stage
FROM golang:1.21 as builder

# Set working directory
WORKDIR /app

# Copy go module files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application for Linux ARM (Raspberry Pi)
RUN GOOS=linux GOARCH=arm64 go build -o vacuum-agents ./cmd/server

# Runtime stage
FROM debian:bookworm-slim

# Install required packages for Raspberry Pi
# Note: This includes dependencies for potential hardware integration
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    alsa-utils \
    libasound2 \
    libpulse0 \
    && rm -rf /var/lib/apt/lists/*

# Create app directory
RUN mkdir -p /app

# Copy binary from builder
COPY --from=builder /app/vacuum-agents /app/vacuum-agents

# Copy configuration and data files
COPY --from=builder /app/config /app/config
COPY --from=builder /app/data /app/data

# Create directories
RUN mkdir -p /app/data /app/logs /app/config

# Set working directory
WORKDIR /app

# Set environment variables
ENV GOPATH=/go
ENV APP_ENV=production
ENV LOG_LEVEL=info

# Expose port
EXPOSE 8080

# Create a non-root user
RUN useradd -m -u 1000 -g 1000 appuser && \
    chown -R appuser:appuser /app

# Switch to non-root user
USER appuser

# Set entrypoint
ENTRYPOINT ["/app/vacuum-agents"]

# Default command (can be overridden)
CMD ["-port", "8080"]
