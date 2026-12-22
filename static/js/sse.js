(function () {
  const handleNewData = globalThis.handleNewData
  
  // Status management
  const statusEl = document.getElementById("status")
  let previousStatus = null
  let fadeOutTimeout = null
  
  const setStatus = (text) => {
    if (!statusEl) return
    
    // Only show notification if status actually changed
    if (previousStatus === text) return
    
    previousStatus = text
    statusEl.textContent = `Status: ${text}`
    
    // Clear any existing fade-out timeout
    if (fadeOutTimeout) {
      clearTimeout(fadeOutTimeout)
      fadeOutTimeout = null
    }
    
    // Show notification (fade in)
    statusEl.classList.add("visible")
    
    // Hide notification after 3 seconds (fade out)
    fadeOutTimeout = setTimeout(() => {
      statusEl.classList.remove("visible")
      fadeOutTimeout = null
    }, 3000)
  }

  if (!window.CHANNEL_SLUG) {
    console.error("Channel slug not found (window.CHANNEL_SLUG not set), cannot establish SSE connection")
    return
  }

  const es = new EventSource(`/channel/${window.CHANNEL_SLUG}`)
  globalThis.addEventListener("beforeunload", () => es.close())

  es.addEventListener("open", () => {
    setStatus("Connected")
  })
  
  es.addEventListener("message", (ev) => handleNewData(ev.data))
  es.addEventListener("ping", (ev) => console.log("[sse ping]", ev.data))
  es.addEventListener("shutdown", () => {
    setStatus("Server restarting…")
    es.close()
  })
  
  es.addEventListener("error", () => {
    if (es.readyState === EventSource.CONNECTING) {
      setStatus("Connecting...")
    } else {
      setStatus("Disconnected")
    }
  })
})();
