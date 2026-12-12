(function () {
  /**
   * Elements
   */
  const logsEl = document.getElementById("logs")

  /**
   * Helper to format a Date as "yyyy-mm-dd hh:mm:ss" (local time)
   */
  const formatTimestamp = (date) => {
    const pad = (n) => String(n).padStart(2, "0")
    const year = date.getFullYear()
    const month = pad(date.getMonth() + 1) // months are 0-indexed
    const day = pad(date.getDate())
    const hours = pad(date.getHours())
    const minutes = pad(date.getMinutes())
    const seconds = pad(date.getSeconds())
    return `${year}-${month}-${day} ${hours}:${minutes}:${seconds}`
  }

  /**
   * Helper to format a Date as "yyyy-mm-dd hh:mm:ss" (UTC time)
   */
  const formatTimestampUTC = (date) => {
    const pad = (n) => String(n).padStart(2, "0")
    const year = date.getUTCFullYear()
    const month = pad(date.getUTCMonth() + 1)
    const day = pad(date.getUTCDate())
    const hours = pad(date.getUTCHours())
    const minutes = pad(date.getUTCMinutes())
    const seconds = pad(date.getUTCSeconds())
    return `${year}-${month}-${day} ${hours}:${minutes}:${seconds}`
  }

  /**
   * Make log element
   * 
   * Security: Uses textContent instead of innerHTML to prevent XSS attacks.
   * This ensures that any HTML/JavaScript in log messages is displayed as
   * plain text rather than being executed.
   */
  const makeLogElement = (data) => {
    if (typeof data !== "string") {
      return null;
    }

    // Log container
    const logEl = document.createElement("div");
    logEl.classList.add("log");

    // Timestamp (both local and UTC)
    const timestampEl = document.createElement("div");
    timestampEl.classList.add("log__timestamp");
    const now = new Date();
    timestampEl.textContent = `${formatTimestamp(now)} (UTC ${formatTimestampUTC(now)})`;

    // Data ...try to parse data as JSON & prettify, otherwise use as string
    const dataEl = document.createElement("pre");
    dataEl.classList.add("log__value");
    try {
      // as json
      const jsonObject = JSON.parse(data)
      const formattedJsonString = JSON.stringify(jsonObject, null, 2)
      // XSS Protection: Using textContent prevents script execution
      dataEl.textContent = formattedJsonString
    } catch (_err) {
      // as string
      // XSS Protection: Using textContent prevents script execution
      dataEl.textContent = data
    }

    // Assemble
    logEl.appendChild(timestampEl)
    logEl.appendChild(dataEl)
    return logEl
  }

  /**
   * Append data in DOM
   */
  const appendData = (data) => {
    const el = makeLogElement(data)
    if (!el) return
    logsEl.appendChild(el)
    el.scrollIntoView({ behavior: "smooth" })
  }

  /**
   * Get channel slug from window.CHANNEL_SLUG or extract from URL path
   */
  const getChannelSlug = () => {
    if (window.CHANNEL_SLUG) {
      return window.CHANNEL_SLUG
    }
    // Extract from URL path: /channel/my-channel -> my-channel
    const match = window.location.pathname.match(/^\/channel\/([^/]+)$/)
    return match ? match[1] : null
  }

  /**
   * Handle submit from human
   */
  const handleHumanSubmit = (ev) => {
    ev.preventDefault()
    const input = ev.target.elements.form__text
    const data = input.value

    const channelSlug = getChannelSlug()
    if (!channelSlug) {
      console.error("Channel slug not found")
      return
    }

    fetch(`/channel/${channelSlug}`, {
      method: "POST",
      body: data,
    })
      .then((response) => {
        if (!response.ok) {
          throw new Error("Network response was not ok")
        }
      })
      .catch((error) => {
        console.error("There was a problem with the fetch operation:", error)
      })
      .finally(() => {
        input.value = ""
      })
  }

  /**
   * Handle remote submit
   */
  const handleNewData = (data) => {
    appendData(data)
  }

  globalThis.handleHumanSubmit = handleHumanSubmit
  globalThis.handleNewData = handleNewData
})();
