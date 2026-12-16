#!/bin/bash

# Build script for ODROID (ARM64)

echo "Building Vacuum Agent Harness for ODROID (ARM64)..."

# Cross-compile for Linux ARM64
GOOS=linux GOARCH=arm64 go build -o vacuum-agents-odroid -ldflags="-s -w" ./cmd/server/main.go

if [ $? -eq 0 ]; then
    echo "Build successful!"
    echo "File: vacuum-agents-odroid"
    ls -lh vacuum-agents-odroid
    
    # Show file type
    file vacuum-agents-odroid
else
    echo "Build failed!"
    exit 1
fi
