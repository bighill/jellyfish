#!/bin/bash

echo "Sending example log messages..."

# 1. Plain text log message
curl -X POST -d "some log message" "http://localhost:5511/channel/test-channel"
sleep 0.1

# 2. JSON formatted log
curl -X POST -d '{"level":"info","message":"User logged in","timestamp":"2026-01-27T10:30:00Z","user_id":12345}' "http://localhost:5511/channel/test-channel"
sleep 0.1

# 3. Multi-line log message
curl -X POST -d "ERROR: Database connection failed
Stack trace:
  at Database.connect() line 42
  at UserService.getUser() line 15
  at Handler.process() line 8" "http://localhost:5511/channel/test-channel"
sleep 0.1

# 4. Structured log with metadata
curl -X POST -d '[2026-01-27 10:30:15] WARNING: High memory usage detected (85%) - Process: web-server PID: 1234' "http://localhost:5511/channel/test-channel"
sleep 0.1

# 5. Simple info message
curl -X POST -d "INFO: Request completed successfully - Status: 200 - Duration: 45ms" "http://localhost:5511/channel/test-channel"

echo ""
echo "Done sending example messages."