# Jellyfish

Log listener service with user-defined channels

Accept POST requests with log messages and display them in real-time via Server-Sent Events (SSE). Each channel is identified by a unique slug.

## Usage

**Run the log listener service**

```bash
go build -o jellyfish && ./jellyfish
```

Or run without building: `go run .`

The service will start on port 5511 (or the port specified by the `PORT` environment variable).

**View a channel**

Visit `http://localhost:5511/channel/your-channel-name` in your browser to view logs for a specific channel.

**Send logs to a channel**

Send logs via HTTP POST to `/channel/:slug` where `:slug` is your channel name.

Channel names can contain letters, numbers, dashes, and underscores.

**Examples:**

Via curl

```bash
# Send a log message to a channel
curl -X POST -d 'some log message' http://localhost:5511/channel/my-channel

# Send JSON
curl -X POST -d '{"level":"info","message":"User logged in"}' http://localhost:5511/channel/my-channel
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

## Stack

- Golang
- Vanilla JS & CSS
- Server-Sent Events (SSE)
