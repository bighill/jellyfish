# Jellyfish – Tidy‑up Checklist

Below is a consolidated list of the recommendations from the audit, each with a checkbox to track progress.  
(✅ = done, ⬜ = pending)

## ✅ Security & Hardening
- [ ] **Escape SSE special lines** – Ensure that any line beginning with `event:`, `id:` or `retry:` is escaped or prefixed so an attacker cannot spoof SSE events.
- [ ] **Request‑body size handling** – Return `413 Payload Too Large` when the request exceeds `maxRequestBodySize` instead of a generic `500`.
- [ ] **Slug length limit** – Enforce a maximum slug length (e.g., ≤ 64 characters) in `isValidChannelSlug`.
- [ ] **TLS guidance** – Add documentation on terminating TLS (reverse‑proxy or `RunTLS`) for production deployments.

## ⚙️ Concurrency & Reliability
- [ ] **Fix broadcast vs. channel‑close race** – Refactor `channelMgr.clearAll()` so it never closes a channel while a broadcast may be sending.  
  Suggested approach: replace the clients map with a new one, close the old channels *after* the map swap, or add a `closed` flag with proper locking.
- [ ] **Graceful broker shutdown** – When clearing brokers, signal clients to disconnect before dropping the map (e.g., using a context or a “closing” flag).

## 📈 Performance & Resource Management
- [ ] **Configurable buffers & limits** – Make `clientChannelBuffer`, `maxRequestBodySize`, and cleanup interval (`1 hour`) configurable via environment variables.
- [ ] **Replace manual static file serving** – Use `http.FS` (or Gin’s `StaticFS`) to serve the embedded `static` directory, which automatically handles mime types, caching headers, and path sanitisation.
- [ ] **Add `Cache‑Control` / `ETag` headers** for static assets to improve client caching.
- [ ] **Structured logging** – Switch from `log.Println` to a lightweight structured logger (e.g., `zerolog`) for easier log aggregation.

## 🧹 Code Quality & Maintainability
- [ ] **Centralise constant strings** – Extract repeated header names and other magic strings into package‑level constants.
- [ ] **Improve path handling** – Use `path.Join` (and trim leading slashes) when building file paths for static assets to avoid double‑slashes.
- [ ] **Add unit tests**
  - [ ] Validate `isValidChannelSlug` (including length limit).
  - [ ] Test `serveStatic` mime detection and fallback.
  - [ ] Verify `messageBroker` subscribe/broadcast/unsubscribe behavior under concurrent send/close.
- [ ] **Update README** – Document:
  - Security considerations (SSE escaping, TLS recommendation, slug entropy).
  - How to configure optional parameters via environment variables.
  - Instructions for running the service (port env var, embedding, etc.).

## 📦 Deployment & Operations
- [ ] **Health endpoints** – Add `/ready` and `/live` (or similar) endpoints if the service will run in Kubernetes or other orchestrators.
- [ ] **Hourly cleanup documentation** – Explain why the cleanup exists, its impact, and how to adjust the interval.

---

Feel free to prioritize any of the items above. Let me know which ones you’d like me to start implementing!
