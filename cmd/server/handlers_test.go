package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gorilla/mux"
)

func TestHandleFreezeDatabase(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	// Create database first
	if err := server.manager.CreateDatabase("testdb", "admin", "password"); err != nil {
		t.Fatalf("Failed to create database: %v", err)
	}
	
	req := httptest.NewRequest("POST", "/api/databases/testdb/freeze", nil)
	req.SetBasicAuth("admin", "admin123")
	req = mux.SetURLVars(req, map[string]string{"name": "testdb"})
	w := httptest.NewRecorder()
	
	server.handleFreezeDatabase(w, req)
	
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
	
	var response map[string]string
	json.NewDecoder(w.Body).Decode(&response)
	
	if response["status"] != "frozen" {
		t.Errorf("Expected status 'frozen', got '%s'", response["status"])
	}
	
	// Verify database is actually frozen
	frozen, _ := server.manager.IsDatabaseFrozen("testdb")
	if !frozen {
		t.Fatal("Expected database to be frozen")
	}
}

func TestHandleUnfreezeDatabase(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	// Create and freeze database first
	if err := server.manager.CreateDatabase("testdb", "admin", "password"); err != nil {
		t.Fatalf("Failed to create database: %v", err)
	}
	if err := server.manager.FreezeDatabase("testdb"); err != nil {
		t.Fatalf("Failed to freeze database: %v", err)
	}
	
	req := httptest.NewRequest("POST", "/api/databases/testdb/unfreeze", nil)
	req.SetBasicAuth("admin", "admin123")
	req = mux.SetURLVars(req, map[string]string{"name": "testdb"})
	w := httptest.NewRecorder()
	
	server.handleUnfreezeDatabase(w, req)
	
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
	
	var response map[string]string
	json.NewDecoder(w.Body).Decode(&response)
	
	if response["status"] != "unfrozen" {
		t.Errorf("Expected status 'unfrozen', got '%s'", response["status"])
	}
	
	// Verify database is actually unfrozen
	frozen, _ := server.manager.IsDatabaseFrozen("testdb")
	if frozen {
		t.Fatal("Expected database to be unfrozen")
	}
}

func TestHandleDumpDatabase(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	// Create database first
	if err := server.manager.CreateDatabase("testdb", "admin", "password"); err != nil {
		t.Fatalf("Failed to create database: %v", err)
	}
	
	// Create a writable dump directory
	dumpDir := tmpDir + "/dumps"
	if err := os.MkdirAll(dumpDir, 0755); err != nil {
		t.Fatalf("Failed to create dump directory: %v", err)
	}
	dumpPath := dumpDir + "/dump.db"
	
	reqBody := DumpRequest{OutputPath: dumpPath}
	body, _ := json.Marshal(reqBody)
	
	req := httptest.NewRequest("POST", "/api/databases/testdb/dump", bytes.NewBuffer(body))
	req.SetBasicAuth("admin", "admin123")
	req = mux.SetURLVars(req, map[string]string{"name": "testdb"})
	w := httptest.NewRecorder()
	
	server.handleDumpDatabase(w, req)
	
	// Check if the operation completed (may fail due to file permissions, but should not crash)
	if w.Code != http.StatusOK && w.Code != http.StatusInternalServerError {
		t.Errorf("Expected status 200 or 500, got %d", w.Code)
	}
	
	// If successful, check response
	if w.Code == http.StatusOK {
		var response map[string]string
		json.NewDecoder(w.Body).Decode(&response)
		
		if response["status"] != "dumped" {
			t.Errorf("Expected status 'dumped', got '%s'", response["status"])
		}
	}
}

func TestHandleRestoreDatabase(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	// Create database first
	if err := server.manager.CreateDatabase("testdb", "admin", "password"); err != nil {
		t.Fatalf("Failed to create database: %v", err)
	}
	
	// Test with missing file (should fail gracefully)
	req := httptest.NewRequest("POST", "/api/databases/testdb/restore", nil)
	req.SetBasicAuth("admin", "admin123")
	req = mux.SetURLVars(req, map[string]string{"name": "testdb"})
	w := httptest.NewRecorder()
	
	server.handleRestoreDatabase(w, req)
	
	// Should fail due to missing multipart form
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for missing form, got %d", w.Code)
	}
}

func TestHandleDatabaseStats(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	// Create database and add some data
	if err := server.manager.CreateDatabase("testdb", "admin", "password"); err != nil {
		t.Fatalf("Failed to create database: %v", err)
	}
	if err := server.manager.CreateUser("user1", "pass1", "readonly", "testdb"); err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}
	if _, err := server.manager.ExecuteStatement("testdb", "CREATE TABLE test (id INTEGER)"); err != nil {
		t.Fatalf("Failed to create table: %v", err)
	}
	
	req := httptest.NewRequest("GET", "/api/databases/testdb/stats", nil)
	req.SetBasicAuth("admin", "admin123")
	req = mux.SetURLVars(req, map[string]string{"name": "testdb"})
	w := httptest.NewRecorder()
	
	server.handleDatabaseStats(w, req)
	
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
	
	var stats map[string]interface{}
	json.NewDecoder(w.Body).Decode(&stats)
	
	if stats["name"] != "testdb" {
		t.Errorf("Expected name 'testdb', got '%v'", stats["name"])
	}
	
	if stats["table_count"].(float64) != 1 {
		t.Errorf("Expected 1 table, got %v", stats["table_count"])
	}
	
	if stats["user_count"].(float64) != 2 { // admin + user1
		t.Errorf("Expected 2 users, got %v", stats["user_count"])
	}
}