#!/bin/bash

set -e

CONTAINER_NAME="jellyfish"

# Check if container is running
if ! docker ps --format '{{.Names}}' | grep -q "^${CONTAINER_NAME}$"; then
    echo "Container ${CONTAINER_NAME} is not running."
    exit 0
fi

# Stop the container
echo "Stopping container ${CONTAINER_NAME}..."
docker stop "${CONTAINER_NAME}"

echo "Container ${CONTAINER_NAME} has been stopped."
