package main

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

//go:embed static/*
var staticFiles embed.FS

//go:embed templates/*
var templateFiles embed.FS

const (
	// clientChannelBuffer is the buffer size for SSE client channels
	clientChannelBuffer = 10
	// maxRequestBodySize is the maximum size for request bodies (1 MB)
	maxRequestBodySize = 1 << 20
)

// clientMessage is a message delivered to SSE client channels. Data messages
// carry user payloads and are escaped by handleSSE before being written.
// Control messages (shutdown) are written as raw SSE frames and are never
// produced from user input.
type clientMessage struct {
	data     string
	shutdown bool
}

// shutdownFrame is the raw SSE frame sent to clients when the broker shuts down.
const shutdownFrame = "event: shutdown\ndata: broker is shutting down\n\n"

// messageBroker manages SSE client connections and message broadcasting
type messageBroker struct {
	clients map[chan clientMessage]bool
	mu      sync.RWMutex
}

// newMessageBroker creates a new message broker
func newMessageBroker() *messageBroker {
	return &messageBroker{
		clients: make(map[chan clientMessage]bool),
	}
}

// subscribe adds a new client channel and returns it
func (mb *messageBroker) subscribe() chan clientMessage {
	mb.mu.Lock()
	defer mb.mu.Unlock()

	ch := make(chan clientMessage, clientChannelBuffer) // Buffered channel to prevent blocking
	mb.clients[ch] = true
	return ch
}

// unsubscribe removes a client channel
func (mb *messageBroker) unsubscribe(ch chan clientMessage) {
	mb.mu.Lock()
	defer mb.mu.Unlock()

	if _, ok := mb.clients[ch]; ok {
		delete(mb.clients, ch)
		close(ch)
	}
}

// broadcast sends a message to all subscribed clients
func (mb *messageBroker) broadcast(data string) {
	mb.mu.RLock()
	defer mb.mu.RUnlock()

	for ch := range mb.clients {
		select {
		case ch <- clientMessage{data: data}:
		default:
			// Channel is full, skip this client
		}
	}
}

// channelManager manages multiple channel brokers
type channelManager struct {
	brokers map[string]*messageBroker
	mu      sync.RWMutex
}

// newChannelManager creates a new channel manager
func newChannelManager() *channelManager {
	return &channelManager{
		brokers: make(map[string]*messageBroker),
	}
}

// getOrCreateBroker gets an existing broker or creates a new one for the given slug
func (cm *channelManager) getOrCreateBroker(slug string) *messageBroker {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if broker, ok := cm.brokers[slug]; ok {
		return broker
	}

	broker := newMessageBroker()
	cm.brokers[slug] = broker
	return broker
}

// clearAll performs a graceful shutdown of all brokers. It first sends a
// shutdown SSE event to every connected client, then swaps the internal client
// maps before closing the old channels. The swap ensures that any concurrent
// broadcast cannot race with the close operation – the broadcast will see the
// new (empty) map while we close the old channels.
func (cm *channelManager) clearAll() {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	for _, broker := range cm.brokers {
		broker.mu.Lock()
		// Send shutdown control message (non-blocking)
		for ch := range broker.clients {
			select {
			case ch <- clientMessage{shutdown: true}:
			default:
			}
		}
		oldClients := broker.clients
		broker.clients = make(map[chan clientMessage]bool)
		broker.mu.Unlock()

		for ch := range oldClients {
			close(ch)
		}
	}

	cm.brokers = make(map[string]*messageBroker)
}

// Global channel manager instance
var channelMgr = newChannelManager()

// shuttingDown indicates whether a graceful shutdown is in progress.
var shuttingDown atomic.Bool

// isValidChannelSlug validates that a channel slug contains only alphanumeric characters, dashes, and underscores
// and does not exceed a maximum length of 64 characters.
func isValidChannelSlug(slug string) bool {
	if slug == "" {
		return false
	}
	if len(slug) > 64 {
		return false
	}
	matched, _ := regexp.MatchString(`^[a-zA-Z0-9_-]+$`, slug)
	return matched
}

// getPort gets the port for the environment
func getPort() string {
	defaultPort := "5511"
	envPort := os.Getenv("PORT")
	if envPort == "" {
		return defaultPort
	}
	return envPort
}

// securityHeadersMiddleware adds security headers to the response
func securityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("X-XSS-Protection", "1; mode=block")
		c.Next()
	}
}

// corsMiddleware is a middleware that adds CORS headers to the response
func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Accept, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusOK)
			return
		}

		c.Next()
	}
}

// healthHandler returns service health status
func healthHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// setupLogging installs the default slog logger. Logs are JSON by default
// for log aggregation; set LOG_FORMAT=text for human-readable output.
func setupLogging() {
	var handler slog.Handler
	if os.Getenv("LOG_FORMAT") == "text" {
		handler = slog.NewTextHandler(os.Stdout, nil)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, nil)
	}
	slog.SetDefault(slog.New(handler))
}

// requestLogger is a gin middleware that emits one structured log line per request.
func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		slog.Info("request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency", time.Since(start).String(),
			"client", c.ClientIP(),
		)
	}
}

// homeHandler renders the home page template
func homeHandler(c *gin.Context) {
	c.HTML(http.StatusOK, "home.html", nil)
}

// channelPostHandler handles POST requests to send messages to a channel
func channelPostHandler(c *gin.Context) {
	slug := c.Param("slug")

	if !isValidChannelSlug(slug) {
		c.String(http.StatusBadRequest, "Invalid channel slug")
		return
	}

	if shuttingDown.Load() {
		c.String(http.StatusServiceUnavailable, "Broker is shutting down")
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBodySize)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		if strings.Contains(err.Error(), "http: request body too large") {
			c.String(http.StatusRequestEntityTooLarge, "Request body too large")
			return
		}
		c.String(http.StatusInternalServerError, "Error reading request body")
		return
	}

	bodyStr := string(body)
	slog.Info("received log", "channel", slug, "message", bodyStr)

	broker := channelMgr.getOrCreateBroker(slug)
	broker.broadcast(bodyStr)

	c.String(http.StatusOK, "ok")
}

// channelGetHandler handles GET requests to a channel (renders HTML or SSE)
func channelGetHandler(c *gin.Context) {
	slug := c.Param("slug")

	if !isValidChannelSlug(slug) {
		c.String(http.StatusBadRequest, "Invalid channel slug")
		return
	}

	if shuttingDown.Load() {
		c.String(http.StatusServiceUnavailable, "Broker is shutting down")
		return
	}

	acceptHeader := c.GetHeader("Accept")
	if acceptHeader != "" && !strings.Contains(acceptHeader, "text/html") {
		handleSSE(c, slug)
		return
	}

	c.HTML(http.StatusOK, "channel.html", gin.H{"ChannelSlug": slug})
}

// handleSSE handles Server-Sent Events connections for a specific channel
func handleSSE(c *gin.Context, slug string) {
	if shuttingDown.Load() {
		c.String(http.StatusServiceUnavailable, "Broker is shutting down")
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Access-Control-Allow-Origin", "*")

	broker := channelMgr.getOrCreateBroker(slug)

	clientChan := broker.subscribe()
	defer broker.unsubscribe(clientChan)

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.String(http.StatusInternalServerError, "Streaming not supported")
		return
	}

	fmt.Fprintf(c.Writer, "event: ping\ndata: jellyfish__ping\n\n")
	flusher.Flush()

	for {
		select {
		case message, ok := <-clientChan:
			if !ok {
				return
			}
			if message.shutdown {
				fmt.Fprint(c.Writer, shutdownFrame)
				flusher.Flush()
				return
			}
			lines := strings.Split(message.data, "\n")
			for _, line := range lines {
				if strings.HasPrefix(line, "event:") || strings.HasPrefix(line, "id:") || strings.HasPrefix(line, "retry:") {
					line = " " + line
				}
				fmt.Fprintf(c.Writer, "data: %s\n", line)
			}
			fmt.Fprint(c.Writer, "\n")
			flusher.Flush()
		case <-c.Request.Context().Done():
			return
		}
	}
}

func main() {
	setupLogging()

	port := getPort()

	gin.SetMode(gin.ReleaseMode)

	r := gin.New()

	tmpl, err := loadTemplates()
	if err != nil {
		slog.Error("failed to load templates", "error", err)
		os.Exit(1)
	}
	r.SetHTMLTemplate(tmpl)

	r.Use(requestLogger())
	r.Use(gin.Recovery())
	r.Use(securityHeadersMiddleware())
	r.Use(corsMiddleware())

	r.GET("/health", healthHandler)
	r.GET("/", homeHandler)
	r.GET("/channel/:slug", channelGetHandler)
	r.POST("/channel/:slug", channelPostHandler)

	staticSubFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		slog.Error("failed to create static sub-FS", "error", err)
		os.Exit(1)
	}
	r.StaticFS("/static", http.FS(staticSubFS))

	srv := &http.Server{Addr: ":" + port, Handler: r}

	slog.Info("jellyfish log listener starting", "port", port)

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- srv.ListenAndServe()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		if err != nil && err != http.ErrServerClosed {
			slog.Error("HTTP server error", "error", err)
			os.Exit(1)
		}
	case sig := <-sigCh:
		slog.Info("received signal, shutting down gracefully", "signal", sig.String())
		// Stop accepting new connections and reject new requests, then
		// notify connected SSE clients and close their connections.
		// shuttingDown stays set: the process is exiting.
		shuttingDown.Store(true)
		channelMgr.clearAll()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			slog.Error("HTTP server graceful shutdown failed", "error", err)
			_ = srv.Close()
		}
	}
}

func loadTemplates() (*template.Template, error) {
	tmpl := template.New("").Funcs(template.FuncMap{})

	entries, err := templateFiles.ReadDir("templates")
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		data, err := templateFiles.ReadFile("templates/" + entry.Name())
		if err != nil {
			return nil, err
		}

		_, err = tmpl.New(entry.Name()).Parse(string(data))
		if err != nil {
			return nil, err
		}
	}

	return tmpl, nil
}
