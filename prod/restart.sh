#!/bin/bash

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Stop the container if it's running
"${SCRIPT_DIR}/stop.sh" || true

# Wait a moment for cleanup
sleep 1

# Start the container
"${SCRIPT_DIR}/run.sh"
