#!/bin/bash

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

cd "$PROJECT_DIR"

# Container name
CONTAINER_NAME="jellyfish"

# Port (default 5511, can be overridden)
PORT="${PORT:-5511}"

# Check if container already exists and is running
if docker ps --format '{{.Names}}' | grep -q "^${CONTAINER_NAME}$"; then
    echo "Container ${CONTAINER_NAME} is already running."
    echo "Use './prod/stop.sh' to stop it first, or './prod/restart.sh' to restart it."
    exit 1
fi

# Remove existing container if it exists (stopped)
if docker ps -a --format '{{.Names}}' | grep -q "^${CONTAINER_NAME}$"; then
    echo "Removing existing stopped container..."
    docker rm "${CONTAINER_NAME}"
fi

# Build the Docker image
echo "Building Docker image..."
docker build -t jellyfish:latest .

# Run the container
echo "Starting container ${CONTAINER_NAME} on port ${PORT}..."
docker run -d \
    --name "${CONTAINER_NAME}" \
    --restart unless-stopped \
    -p "${PORT}:${PORT}" \
    -e PORT="${PORT}" \
    jellyfish:latest

echo "Container ${CONTAINER_NAME} is running on port ${PORT}"
echo "View logs with: docker logs -f ${CONTAINER_NAME}"
