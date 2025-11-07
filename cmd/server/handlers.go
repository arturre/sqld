package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	
	"github.com/gorilla/mux"
)

func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	dbName := vars["database"]
	
	if dbName == "" {
		http.Error(w, "Database name is required", http.StatusBadRequest)
		return
	}
	
	var req QueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	
	results, err := s.manager.ExecuteQuery(dbName, req.Query)
	if err != nil {
		http.Error(w, "Query execution failed", http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(results); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleExec(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	dbName := vars["database"]
	
	var req StatementRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	
	rowsAffected, err := s.manager.ExecuteStatement(dbName, req.Statement)
	if err != nil {
		http.Error(w, "Statement execution failed", http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]interface{}{
		"rows_affected": rowsAffected,
		"status":        "success",
	}); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleFreezeDatabase(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	name := vars["name"]
	
	if err := s.manager.FreezeDatabase(name); err != nil {
		http.Error(w, "Failed to freeze database", http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "frozen"}); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleUnfreezeDatabase(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	name := vars["name"]
	
	if err := s.manager.UnfreezeDatabase(name); err != nil {
		http.Error(w, "Failed to unfreeze database", http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "unfrozen"}); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleDumpDatabase(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	name := strings.ReplaceAll(strings.ReplaceAll(vars["name"], "\n", ""), "\r", "")
	
	if name == "" {
		http.Error(w, "Database name is required", http.StatusBadRequest)
		return
	}
	
	var req DumpRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.OutputPath == "" {
		http.Error(w, "Output path is required", http.StatusBadRequest)
		return
	}

	if !filepath.IsAbs(req.OutputPath) {
		http.Error(w, "Output path must be absolute", http.StatusBadRequest)
		return
	}
	
	// Freeze database
	if err := s.manager.FreezeDatabase(name); err != nil {
		http.Error(w, "Failed to freeze database", http.StatusInternalServerError)
		return
	}
	
	// Dump database
	err := s.manager.DumpDatabase(name, req.OutputPath)
	
	// Unfreeze database
	unfreezeErr := s.manager.UnfreezeDatabase(name)
	if unfreezeErr != nil && err == nil {
		err = unfreezeErr
	}
	
	if err != nil {
		http.Error(w, "Failed to dump database", http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "dumped", "path": req.OutputPath}); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleRestoreDatabase(w http.ResponseWriter, r *http.Request) {
	authUsername, authPassword, _ := r.BasicAuth()
	vars := mux.Vars(r)
	name := vars["name"]
	
	if name == "" {
		http.Error(w, "Database name is required", http.StatusBadRequest)
		return
	}
	
	// Check permissions - only superadmin or dbadmin for this database
	if authUsername != s.config.SuperAdmin.Username {
		if user, ok := s.manager.AuthenticateUser(authUsername, authPassword); !ok || user.Role != "dbadmin" || user.Database != name {
			http.Error(w, "Only superadmin or database admin can restore database", http.StatusForbidden)
			return
		}
	}
	
	// Parse multipart form with default max size if not configured
	maxSize := int64(32) << 20 // Default 32MB
	if s.config != nil && s.config.Server.MaxUploadSizeMB > 0 {
		maxSize = int64(s.config.Server.MaxUploadSizeMB) << 20
	}
	if err := r.ParseMultipartForm(maxSize); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}
	
	file, _, err := r.FormFile("database")
	if err != nil {
		http.Error(w, "No database file provided", http.StatusBadRequest)
		return
	}
	defer file.Close()
	
	// Create temporary file
	tempFile, err := os.CreateTemp("", "restore_*.db")
	if err != nil {
		http.Error(w, "Failed to create temp file", http.StatusInternalServerError)
		return
	}
	defer func() {
		tempFile.Close()
		os.Remove(tempFile.Name())
	}()
	
	// Copy uploaded file to temp file
	if _, err := io.Copy(tempFile, file); err != nil {
		http.Error(w, "Failed to save uploaded file", http.StatusInternalServerError)
		return
	}
	
	// Restore database
	if err := s.manager.RestoreDatabase(name, tempFile.Name()); err != nil {
		http.Error(w, "Failed to restore database", http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "restored"}); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}
}

func (s *Server) handleDatabaseStats(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	name := vars["name"]
	
	stats, err := s.manager.GetDatabaseStats(name)
	if err != nil {
		http.Error(w, "Failed to get database stats", http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(stats); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}
}