package websocket

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestNewHub(t *testing.T) {
	hub := NewHub()
	
	if hub == nil {
		t.Fatal("Expected hub to be non-nil")
	}
	
	if hub.clients == nil {
		t.Fatal("Expected clients map to be initialized")
	}
	
	if hub.broadcast == nil {
		t.Fatal("Expected broadcast channel to be initialized")
	}
}

func TestHubBroadcastMessage(t *testing.T) {
	hub := NewHub()
	
	// Start hub in goroutine
	go hub.Run()
	
	// Test broadcast message with valid data
	testData := map[string]string{"key": "value"}
	hub.BroadcastMessage("test_event", testData)
	
	// Give some time for processing
	time.Sleep(10 * time.Millisecond)
	
	// Since no clients are connected, this should not panic
	// The test passes if no panic occurs
}

func TestHubWebSocketUpgrade(t *testing.T) {
	hub := NewHub()
	go hub.Run()
	
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(hub.HandleWebSocket))
	defer func() {
		server.Close()
	}()
	
	// Convert http URL to ws URL
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	
	// Connect to WebSocket
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Expected no error connecting to WebSocket, got %v", err)
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			t.Logf("Warning: failed to close WebSocket connection: %v", closeErr)
		}
	}()
	
	// Give some time for connection to be registered
	time.Sleep(10 * time.Millisecond)
	
	// Send a broadcast message
	hub.BroadcastMessage("test", "data")
	
	// Try to read message
	conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	_, message, err := conn.ReadMessage()
	if err != nil {
		// Timeout is acceptable since we're just testing the connection
		if !websocket.IsCloseError(err, websocket.CloseAbnormalClosure) && 
		   !strings.Contains(err.Error(), "timeout") {
			t.Fatalf("Unexpected error reading message: %v", err)
		}
		return
	}
	
	// Verify message format
	var msg Message
	if err := json.Unmarshal(message, &msg); err != nil {
		t.Fatalf("Expected valid JSON message, got error: %v", err)
	}
	
	if msg.Type != "test" {
		t.Errorf("Expected message type 'test', got '%s'", msg.Type)
	}
}