package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestHandleLiveness(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	req := httptest.NewRequest("GET", "/health/live", nil)
	w := httptest.NewRecorder()
	
	server.handleLiveness(w, req)
	
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
	
	var response HealthResponse
	json.NewDecoder(w.Body).Decode(&response)
	
	if response.Status != "ok" {
		t.Errorf("Expected status 'ok', got '%s'", response.Status)
	}
	
	contentType := w.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("Expected Content-Type 'application/json', got '%s'", contentType)
	}
}

func TestHandleReadiness(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	req := httptest.NewRequest("GET", "/health/ready", nil)
	w := httptest.NewRecorder()
	
	server.handleReadiness(w, req)
	
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
	
	var response HealthResponse
	json.NewDecoder(w.Body).Decode(&response)
	
	if response.Status != "ready" {
		t.Errorf("Expected status 'ready', got '%s'", response.Status)
	}
}

func TestHandleReadinessWithoutManager(t *testing.T) {
	server := &Server{
		manager: nil,
	}
	
	req := httptest.NewRequest("GET", "/health/ready", nil)
	w := httptest.NewRecorder()
	
	server.handleReadiness(w, req)
	
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected status 503, got %d", w.Code)
	}
}