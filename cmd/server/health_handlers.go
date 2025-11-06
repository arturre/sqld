package main

import (
	"encoding/json"
	"net/http"
)

type HealthResponse struct {
	Status string `json:"status"`
	Time   string `json:"time"`
}

func (s *Server) handleLiveness(w http.ResponseWriter, r *http.Request) {
	response := HealthResponse{
		Status: "ok",
		Time:   "2024-01-01T00:00:00Z",
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

func (s *Server) handleReadiness(w http.ResponseWriter, r *http.Request) {
	// Check if database manager is ready
	if s.manager == nil {
		http.Error(w, "Database manager not ready", http.StatusServiceUnavailable)
		return
	}
	
	// Try to list databases to verify database connection
	if _, err := s.manager.ListDatabases(); err != nil {
		http.Error(w, "Database not ready", http.StatusServiceUnavailable)
		return
	}
	
	response := HealthResponse{
		Status: "ready",
		Time:   "2024-01-01T00:00:00Z",
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}