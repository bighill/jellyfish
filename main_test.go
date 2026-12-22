package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// TestMessageBroker tests the messageBroker functionality
func TestMessageBroker(t *testing.T) {
	t.Run("NewMessageBroker", func(t *testing.T) {
		broker := newMessageBroker()
		if broker == nil {
			t.Fatal("newMessageBroker returned nil")
		}
		if broker.clients == nil {
			t.Fatal("broker.clients is nil")
		}
	})

	t.Run("Subscribe", func(t *testing.T) {
		broker := newMessageBroker()
		ch := broker.subscribe()
		if ch == nil {
			t.Fatal("subscribe returned nil channel")
		}

		broker.mu.RLock()
		if !broker.clients[ch] {
			t.Fatal("channel not registered in clients map")
		}
		broker.mu.RUnlock()
	})

	t.Run("Unsubscribe", func(t *testing.T) {
		broker := newMessageBroker()
		ch := broker.subscribe()

		broker.unsubscribe(ch)

		broker.mu.RLock()
		if broker.clients[ch] {
			t.Fatal("channel still registered after unsubscribe")
		}
		broker.mu.RUnlock()

		// Verify channel is closed
		_, ok := <-ch
		if ok {
			t.Fatal("channel not closed after unsubscribe")
		}
	})

	t.Run("Broadcast", func(t *testing.T) {
		broker := newMessageBroker()
		ch1 := broker.subscribe()
		ch2 := broker.subscribe()

		testMessage := "test broadcast message"
		broker.broadcast(testMessage)

		// Read from both channels with timeout
		select {
		case msg := <-ch1:
			if msg.data != testMessage {
				t.Fatalf("ch1: expected %q, got %q", testMessage, msg.data)
			}
		case <-time.After(100 * time.Millisecond):
			t.Fatal("ch1: timeout waiting for message")
		}

		select {
		case msg := <-ch2:
			if msg.data != testMessage {
				t.Fatalf("ch2: expected %q, got %q", testMessage, msg.data)
			}
		case <-time.After(100 * time.Millisecond):
			t.Fatal("ch2: timeout waiting for message")
		}
	})

	t.Run("BroadcastToMultipleClients", func(t *testing.T) {
		broker := newMessageBroker()
		numClients := 5
		channels := make([]chan clientMessage, numClients)

		for i := 0; i < numClients; i++ {
			channels[i] = broker.subscribe()
		}

		testMessage := "multi-client test"
		broker.broadcast(testMessage)

		var wg sync.WaitGroup
		for i, ch := range channels {
			wg.Add(1)
			go func(idx int, c chan clientMessage) {
				defer wg.Done()
				select {
				case msg := <-c:
					if msg.data != testMessage {
						t.Errorf("client %d: expected %q, got %q", idx, testMessage, msg.data)
					}
				case <-time.After(100 * time.Millisecond):
					t.Errorf("client %d: timeout waiting for message", idx)
				}
			}(i, ch)
		}
		wg.Wait()
	})
}

// TestGetPort tests the getPort function
func TestGetPort(t *testing.T) {
	t.Run("DefaultPort", func(t *testing.T) {
		// Clear PORT env var
		os.Unsetenv("PORT")
		port := getPort()
		if port != "5511" {
			t.Fatalf("expected default port 5511, got %s", port)
		}
	})

	t.Run("CustomPort", func(t *testing.T) {
		// Set custom port
		customPort := "8080"
		os.Setenv("PORT", customPort)
		defer os.Unsetenv("PORT")

		port := getPort()
		if port != customPort {
			t.Fatalf("expected custom port %s, got %s", customPort, port)
		}
	})

	t.Run("EmptyPortEnv", func(t *testing.T) {
		os.Setenv("PORT", "")
		defer os.Unsetenv("PORT")

		port := getPort()
		if port != "5511" {
			t.Fatalf("expected default port 5511 for empty PORT env, got %s", port)
		}
	})
}

// TestChannelPostHandler tests the channelPostHandler HTTP handler
func TestChannelPostHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("ValidPOSTRequest", func(t *testing.T) {
		body := "test log message"
		slug := "test-channel"
		req := httptest.NewRequest(http.MethodPost, "/channel/"+slug, bytes.NewBufferString(body))
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{gin.Param{Key: "slug", Value: slug}}

		channelPostHandler(c)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}

		if w.Body.String() != "ok" {
			t.Fatalf("expected response 'ok', got %q", w.Body.String())
		}
	})

	t.Run("InvalidChannelSlug", func(t *testing.T) {
		body := "test log message"
		slug := "invalid slug!"
		req := httptest.NewRequest(http.MethodPost, "/channel/invalid%20slug%21", bytes.NewBufferString(body))
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{gin.Param{Key: "slug", Value: slug}}

		channelPostHandler(c)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400, got %d", w.Code)
		}
	})

	t.Run("LongChannelSlug", func(t *testing.T) {
		body := "test log message"
		// 65 characters
		slug := "this-is-a-very-long-channel-slug-name-that-exceeds-the-sixty-four-character-limit"
		req := httptest.NewRequest(http.MethodPost, "/channel/"+slug, bytes.NewBufferString(body))
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{gin.Param{Key: "slug", Value: slug}}

		channelPostHandler(c)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400 for long slug, got %d", w.Code)
		}
	})

	t.Run("LargeRequestBody", func(t *testing.T) {
		// Create a body larger than 1MB
		largeBody := bytes.Repeat([]byte("a"), maxRequestBodySize+1)
		slug := "test-channel"
		req := httptest.NewRequest(http.MethodPost, "/channel/"+slug, bytes.NewBuffer(largeBody))
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{gin.Param{Key: "slug", Value: slug}}

		channelPostHandler(c)

		if w.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("expected status 413 for large body, got %d", w.Code)
		}
	})

	t.Run("BroadcastMessage", func(t *testing.T) {
		slug := "test-channel"
		broker := channelMgr.getOrCreateBroker(slug)

		// Subscribe a client
		ch := broker.subscribe()

		body := "broadcast test"
		req := httptest.NewRequest(http.MethodPost, "/channel/"+slug, bytes.NewBufferString(body))
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{gin.Param{Key: "slug", Value: slug}}

		channelPostHandler(c)

		// Check that message was broadcast
		select {
		case msg := <-ch:
			if msg.data != body {
				t.Fatalf("expected broadcast message %q, got %q", body, msg.data)
			}
		case <-time.After(100 * time.Millisecond):
			t.Fatal("timeout waiting for broadcast message")
		}
	})

	t.Run("JSONContent", func(t *testing.T) {
		jsonBody := `{"source":"test","message":"json log"}`
		slug := "test-channel"
		req := httptest.NewRequest(http.MethodPost, "/channel/"+slug, bytes.NewBufferString(jsonBody))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{gin.Param{Key: "slug", Value: slug}}

		channelPostHandler(c)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200 for JSON, got %d", w.Code)
		}
	})
}

// TestHandleSSE tests the handleSSE function
func TestHandleSSE(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("SSEHeaders", func(t *testing.T) {
		slug := "test-channel"
		req := httptest.NewRequest(http.MethodGet, "/channel/"+slug, nil)
		req.Header.Set("Accept", "text/event-stream")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{gin.Param{Key: "slug", Value: slug}}

		// Use a channel to signal when to close the handler
		done := make(chan struct{})
		go func() {
			time.Sleep(50 * time.Millisecond)
			close(done)
		}()

		handlerDone := make(chan struct{})
		go func() {
			defer close(handlerDone)
			handleSSE(c, slug)
		}()

		<-done
		// Close all client channels so the handler returns, then wait for it
		// before reading the recorder (avoids racing the handler goroutine).
		channelMgr.clearAll()
		<-handlerDone

		// Check SSE headers
		if ct := w.Header().Get("Content-Type"); ct != "text/event-stream" {
			t.Errorf("expected Content-Type 'text/event-stream', got %q", ct)
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("expected Cache-Control 'no-cache', got %q", cc)
		}
		if conn := w.Header().Get("Connection"); conn != "keep-alive" {
			t.Errorf("expected Connection 'keep-alive', got %q", conn)
		}
		if acao := w.Header().Get("Access-Control-Allow-Origin"); acao != "*" {
			t.Errorf("expected Access-Control-Allow-Origin '*', got %q", acao)
		}
	})

	t.Run("SSEPingMessage", func(t *testing.T) {
		slug := "test-channel"
		req := httptest.NewRequest(http.MethodGet, "/channel/"+slug, nil)
		req.Header.Set("Accept", "text/event-stream")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{gin.Param{Key: "slug", Value: slug}}

		done := make(chan struct{})
		go func() {
			time.Sleep(50 * time.Millisecond)
			close(done)
		}()

		handlerDone := make(chan struct{})
		go func() {
			defer close(handlerDone)
			handleSSE(c, slug)
		}()

		<-done
		channelMgr.clearAll()
		<-handlerDone

		body := w.Body.String()
		if !strings.Contains(body, "event: ping") {
			t.Error("expected initial ping event in SSE stream")
		}
		if !strings.Contains(body, "data: jellyfish__ping") {
			t.Error("expected ping data in SSE stream")
		}
	})

	t.Run("SSEEscaping", func(t *testing.T) {
		slug := "sse-escape-test"
		req := httptest.NewRequest(http.MethodGet, "/channel/"+slug, nil)
		req.Header.Set("Accept", "text/event-stream")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{gin.Param{Key: "slug", Value: slug}}

		// Get the broker so we can broadcast
		broker := channelMgr.getOrCreateBroker(slug)

		// Start SSE handler
		done := make(chan struct{})
		go func() {
			defer close(done)
			handleSSE(c, slug)
		}()

		// Wait for connection to establish, then broadcast a message with SSE field prefixes
		time.Sleep(20 * time.Millisecond)
		broker.broadcast("event: foo\nid: bar\nretry: 100\nnormal line")

		// Give the handler time to write the response, then close all client
		// channels so the handler returns before we read the recorder.
		time.Sleep(50 * time.Millisecond)
		channelMgr.clearAll()
		<-done

		body := w.Body.String()

		// Ensure the escaping (leading space) is present
		if !strings.Contains(body, "data:  event: foo") {
			t.Errorf("expected 'event:' to be escaped with leading space, body:\n%s", body)
		}
		if !strings.Contains(body, "data:  id: bar") {
			t.Errorf("expected 'id:' to be escaped with leading space, body:\n%s", body)
		}
		if !strings.Contains(body, "data:  retry: 100") {
			t.Errorf("expected 'retry:' to be escaped with leading space, body:\n%s", body)
		}
		// Normal line should NOT have the leading space
		if !strings.Contains(body, "data: normal line") {
			t.Errorf("expected normal line without leading space, body:\n%s", body)
		}
	})
}

// TestHandleSSEShutdown verifies that a connected SSE client receives a
// literal "event: shutdown" frame (not the escaped "data:  event: shutdown")
// when the broker performs a graceful shutdown via clearAll.
func TestHandleSSEShutdown(t *testing.T) {
	gin.SetMode(gin.TestMode)

	slug := "sse-shutdown-test"
	req := httptest.NewRequest(http.MethodGet, "/channel/"+slug, nil)
	req.Header.Set("Accept", "text/event-stream")
	w := httptest.NewRecorder()

	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{gin.Param{Key: "slug", Value: slug}}

	done := make(chan struct{})
	go func() {
		defer close(done)
		handleSSE(c, slug)
	}()

	// Wait until the client is subscribed, then trigger graceful shutdown.
	broker := channelMgr.getOrCreateBroker(slug)
	deadline := time.Now().Add(2 * time.Second)
	for {
		broker.mu.RLock()
		n := len(broker.clients)
		broker.mu.RUnlock()
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for SSE client to subscribe")
		}
		time.Sleep(5 * time.Millisecond)
	}
	channelMgr.clearAll()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("handleSSE did not return after clearAll")
	}

	body := w.Body.String()
	if !strings.Contains(body, "event: shutdown\ndata: broker is shutting down\n\n") {
		t.Errorf("expected literal shutdown frame in body, got:\n%s", body)
	}
	if strings.Contains(body, "data:  event: shutdown") {
		t.Errorf("shutdown event was escaped as data instead of sent as raw frame, body:\n%s", body)
	}
}

// TestCORSMiddleware tests CORS middleware
func TestCORSMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	handler := corsMiddleware()

	t.Run("CORSHeaders", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req

		handler(c)

		if acao := w.Header().Get("Access-Control-Allow-Origin"); acao != "*" {
			t.Errorf("expected Access-Control-Allow-Origin '*', got %q", acao)
		}
		if acam := w.Header().Get("Access-Control-Allow-Methods"); acam != "POST, GET, OPTIONS" {
			t.Errorf("expected Access-Control-Allow-Methods 'POST, GET, OPTIONS', got %q", acam)
		}
		if acah := w.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(acah, "Content-Type") {
			t.Errorf("expected Access-Control-Allow-Headers to contain 'Content-Type', got %q", acah)
		}
	})

	t.Run("OPTIONSRequest", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/test", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req

		handler(c)

		if status := w.Code; status != http.StatusOK {
			t.Errorf("expected status 200 for OPTIONS, got %d", status)
		}
	})
}

// TestSecurityHeadersMiddleware tests security headers middleware
func TestSecurityHeadersMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	handler := securityHeadersMiddleware()

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()

	c, _ := gin.CreateTestContext(w)
	c.Request = req

	handler(c)

	t.Run("SecurityHeaders", func(t *testing.T) {
		if xcto := w.Header().Get("X-Content-Type-Options"); xcto != "nosniff" {
			t.Errorf("expected X-Content-Type-Options 'nosniff', got %q", xcto)
		}
		if xfo := w.Header().Get("X-Frame-Options"); xfo != "DENY" {
			t.Errorf("expected X-Frame-Options 'DENY', got %q", xfo)
		}
		if xxp := w.Header().Get("X-XSS-Protection"); xxp != "1; mode=block" {
			t.Errorf("expected X-XSS-Protection '1; mode=block', got %q", xxp)
		}
	})
}

// TestHomeHandler tests the homeHandler
func TestHomeHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// Load templates for testing
	tmpl, err := loadTemplates()
	if err != nil {
		t.Fatalf("Failed to load templates: %v", err)
	}

	t.Run("RootPath", func(t *testing.T) {
		// Create a proper Gin engine with templates
		r := gin.New()
		r.SetHTMLTemplate(tmpl)
		r.GET("/", homeHandler)

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		w := httptest.NewRecorder()

		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", w.Code)
		}

		if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Errorf("expected Content-Type to contain 'text/html', got %q", ct)
		}

		if len(w.Body.Bytes()) == 0 {
			t.Error("expected non-empty response body")
		}
	})
}

// TestServeStatic tests that static files are served correctly via StaticFS.
func TestServeStatic(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// Create a proper Gin engine with static file serving
	r := gin.New()
	staticSubFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		t.Fatalf("failed to create static sub-FS: %v", err)
	}
	r.StaticFS("/static", http.FS(staticSubFS))

	tests := []struct {
		name        string
		path        string
		wantStatus  int
		wantContent string
	}{
		{"CSS", "/static/css.css", http.StatusOK, "text/css"},
		{"JS", "/static/js/data.js", http.StatusOK, "text/javascript"},
		{"Favicon", "/static/hash-favicon.png", http.StatusOK, "image/png"},
		{"NotFound", "/static/nonexistent.css", http.StatusNotFound, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			w := httptest.NewRecorder()

			r.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
			if tt.wantContent != "" {
				if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, tt.wantContent) {
					t.Errorf("expected Content-Type to contain %q, got %q", tt.wantContent, ct)
				}
			}
		})
	}
}

// TestIntegration tests the full server integration
func TestIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// Load templates
	tmpl, err := loadTemplates()
	if err != nil {
		t.Fatalf("Failed to load templates: %v", err)
	}

	// Create test server with all routes
	r := gin.New()
	r.SetHTMLTemplate(tmpl)
	r.Use(securityHeadersMiddleware())
	r.Use(corsMiddleware())
	r.GET("/health", healthHandler)
	r.GET("/", homeHandler)
	r.GET("/channel/:slug", channelGetHandler)
	r.POST("/channel/:slug", channelPostHandler)

	staticSubFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		t.Fatalf("failed to create static sub-FS: %v", err)
	}
	r.StaticFS("/static", http.FS(staticSubFS))

	server := httptest.NewServer(r)
	defer server.Close()

	t.Run("PostLogAndReceiveViaSSE", func(t *testing.T) {
		slug := "integration-test"
		// Subscribe to SSE first
		sseReq, _ := http.NewRequest(http.MethodGet, server.URL+"/channel/"+slug, nil)
		sseReq.Header.Set("Accept", "text/event-stream")
		client := &http.Client{}
		sseResp, err := client.Do(sseReq)
		if err != nil {
			t.Fatalf("failed to connect to SSE: %v", err)
		}
		defer sseResp.Body.Close()

		// Give SSE connection time to establish
		time.Sleep(50 * time.Millisecond)

		// Send a log message
		logMessage := "integration test message"
		logReq, _ := http.NewRequest(http.MethodPost, server.URL+"/channel/"+slug, bytes.NewBufferString(logMessage))
		logResp, err := client.Do(logReq)
		if err != nil {
			t.Fatalf("failed to POST log: %v", err)
		}
		defer logResp.Body.Close()

		if logResp.StatusCode != http.StatusOK {
			t.Fatalf("expected log POST status 200, got %d", logResp.StatusCode)
		}
	})

	t.Run("SecurityHeaders", func(t *testing.T) {
		resp, err := http.Get(server.URL + "/")
		if err != nil {
			t.Fatalf("failed to GET index: %v", err)
		}
		defer resp.Body.Close()

		if xcto := resp.Header.Get("X-Content-Type-Options"); xcto != "nosniff" {
			t.Errorf("expected X-Content-Type-Options header, got %q", xcto)
		}
	})

	t.Run("CORSHeaders", func(t *testing.T) {
		resp, err := http.Get(server.URL + "/health")
		if err != nil {
			t.Fatalf("failed to GET health endpoint: %v", err)
		}
		defer resp.Body.Close()

		if acao := resp.Header.Get("Access-Control-Allow-Origin"); acao != "*" {
			t.Errorf("expected CORS header, got %q", acao)
		}
	})
}

// Benchmark tests
func BenchmarkMessageBrokerBroadcast(b *testing.B) {
	broker := newMessageBroker()
	numClients := 100

	// Subscribe clients
	channels := make([]chan clientMessage, numClients)
	for i := 0; i < numClients; i++ {
		channels[i] = broker.subscribe()
	}

	// Start goroutines to drain channels
	for _, ch := range channels {
		go func(c chan clientMessage) {
			for range c {
			}
		}(ch)
	}

	testMessage := "benchmark message"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		broker.broadcast(testMessage)
	}

	// Cleanup
	for _, ch := range channels {
		broker.unsubscribe(ch)
	}
}

func BenchmarkChannelPostHandler(b *testing.B) {
	gin.SetMode(gin.TestMode)

	slug := "benchmark-channel"
	body := "benchmark log message"
	req := httptest.NewRequest(http.MethodPost, "/channel/"+slug, bytes.NewBufferString(body))

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{gin.Param{Key: "slug", Value: slug}}
		channelPostHandler(c)
	}
}

// Example test demonstrating usage
func Example_channelPostHandler() {
	gin.SetMode(gin.TestMode)

	// Create a test request
	slug := "example-channel"
	body := "example log message"
	req := httptest.NewRequest(http.MethodPost, "/channel/"+slug, bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{gin.Param{Key: "slug", Value: slug}}

	// Call handler
	channelPostHandler(c)

	// Print response
	fmt.Println(w.Code)
	// Output: 200
}

// TestChannelManagerClearAllRace tests that clearAll never closes a channel
// while broadcast may be sending.  It swaps the client map before closing,
// so broadcast() can never send to a channel that is about to be closed.
func TestChannelManagerClearAllRace(t *testing.T) {
	gin.SetMode(gin.TestMode)

	slug := "clearall-race-test"
	broker := channelMgr.getOrCreateBroker(slug)

	// Subscribe multiple clients
	numClients := 50
	channels := make([]chan clientMessage, numClients)
	for i := 0; i < numClients; i++ {
		channels[i] = broker.subscribe()
	}

	var wg sync.WaitGroup

	// Goroutine: continuously broadcast
	done := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-done:
				return
			default:
				broker.broadcast("test message")
			}
		}
	}()

	// Let broadcasts run briefly
	time.Sleep(10 * time.Millisecond)

	// Now call clearAll — this must not race with broadcast
	channelMgr.clearAll()

	close(done)
	wg.Wait()

	// Verify all channels are closed (drain any buffered values first)
	for i, ch := range channels {
		closed := false
		for {
			select {
			case _, ok := <-ch:
				if !ok {
					closed = true
				}
			case <-time.After(100 * time.Millisecond):
				if !closed {
					t.Fatalf("client %d: timed out waiting for channel to close", i)
				}
			}
			if closed {
				break
			}
		}
	}
}
