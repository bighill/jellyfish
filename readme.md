# Jellyfish

[![CI](https://github.com/bighill/jellyfish/actions/workflows/ci.yml/badge.svg)](https://github.com/bighill/jellyfish/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Real-time channel messaging via Server-Sent Events. Drop it in anywhere you need a lightweight pub/sub pipe: log aggregation, webhook debugging, live dashboards, team chat, and more.

Each channel is identified by a unique slug. Accept POST requests and display them in real-time via SSE.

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

## How it works

Each channel is a fan-out broker (`messageBroker`) holding a set of subscriber channels; a central `channelManager` maps slugs to brokers.

- **Non-blocking broadcast** — `broadcast` does a non-blocking send to each subscriber (`select` + `default`); slow or stuck clients miss messages instead of stalling publishers. Buffered per-client channels (10 messages) absorb short bursts.
- **Race-free teardown** — `channelManager.clearAll()` (used for graceful shutdown) swaps each broker's client map for a fresh one *before* closing the old channels, so a concurrent `broadcast` can never send on a closed channel. `handleSSE` exits cleanly when its channel is closed.
- **SSE framing is escaped** — user payloads are split on newlines and any line starting with `event:`, `id:` or `retry:` is prefixed with a space, so clients can't inject SSE control frames. Server-initiated control messages (e.g. `shutdown`) use a separate internal type that bypasses escaping.
- **Graceful shutdown** — SIGINT/SIGTERM sets a `shuttingDown` flag (new requests get `503`), sends a `shutdown` SSE event to every client so browsers can stop reconnecting, then drains HTTP connections with a 10s timeout.
- **No persistence** — messages are never stored; brokers exist only in memory. Channels are created on first POST/GET and there is no cleanup beyond shutdown.

### Tradeoffs and known limitations

- **At-most-once delivery** — a subscriber that is briefly slow enough to fill its buffer silently loses messages. Acceptable for log tailing; not for queuing.
- **No replay for late joiners** — new subscribers see only messages published after they connect.
- **Unbounded broker count** — every unique valid slug creates a broker that lives until shutdown. Only an issue at very high slug cardinality; noted here deliberately.
- **No auth, `Access-Control-Allow-Origin: *`** — this is a drop-in debugging/logging pipe, not a multi-tenant service. Put it behind your own auth if you expose it publicly.

## Stack

- Golang
- Vanilla JS & CSS
- Server-Sent Events (SSE)
