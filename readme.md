# Jellyfish

[![CI](https://github.com/bighill/jellyfish/actions/workflows/ci.yml/badge.svg)](https://github.com/bighill/jellyfish/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Real-time channel messaging via Server-Sent Events. Drop it in anywhere you need a lightweight pub/sub pipe: log aggregation, webhook debugging, live dashboards, team chat, and more.

Each channel is identified by a unique slug. Accept POST requests and display them in real-time via SSE.

## Demo

![Jellyfish showing a live deploy log in the `production-deploy` channel](docs/screenshot.png)

```bash
# Publish a log line; every browser watching the channel sees it instantly
curl -X POST -d "deploy started: build #4821" http://localhost:5511/channel/production-deploy
```

## Usage

**Run the log listener service**

```bash
go build -o jellyfish && ./jellyfish
```

Or run without building: `go run .`

The service will start on port 5511 (or the port specified by the `PORT` environment variable).

**View a channel**

Visit `http://localhost:5511/channel/your-channel-name` in your browser to watch logs for a specific channel.

**Send logs to a channel**

Send logs via HTTP POST to `/channel/:slug` where `:slug` is your channel name.

Channel names can contain letters, numbers, dashes, and underscores.

**Examples:**

Via curl

```bash
# Send a log message to a channel
curl -X POST -d 'ahoy' http://localhost:5511/channel/my-channel

# Send JSON
curl -X POST -d '{"foo":"bar"}' http://localhost:5511/channel/my-channel
```

Via JavaScript

```javascript
// text
fetch("http://localhost:5511/channel/my-channel", {
  method: "POST",
  body: "ahoy",
});

// json
fetch("http://localhost:5511/channel/my-channel", {
  method: "POST",
  body: JSON.stringify({ foo: "bar" }),
});
```

**Health check**

```bash
curl http://localhost:5511/health
```

**Run with Docker**

```bash
docker build -t jellyfish .
docker run --rm -p 5511:5511 jellyfish
```

The image is multi-stage, runs as a non-root user, and ships a `HEALTHCHECK` against `/health`. Set a different port with `-e PORT=8080 -p 8080:8080`.

## Development

Prerequisites: Go 1.24 (CI, Dockerfile and `go.mod` are all pinned to it).

```bash
go test ./...          # run tests
go vet ./...           # vet

# live reload (optional): go install github.com/air-verse/air@latest
./dev/run.sh           # wraps air
```

`dev/` holds local helpers (`run.sh`, `test.sh`, `send-log.sh`) and `tmp/` is gitignored build output.

## Stack

- Golang
- Vanilla JS & CSS
- Server-Sent Events (SSE)
