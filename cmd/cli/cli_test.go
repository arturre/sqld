package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func setupTestCLI() (*CLI, *httptest.Server) {
	// Create a test server that mimics the API
	mux := http.NewServeMux()
	
	// Mock auth endpoint
	mux.HandleFunc("/api/auth", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "success"})
	})
	
	// Mock databases endpoints
	mux.HandleFunc("/api/databases", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			json.NewEncoder(w).Encode([]string{"testdb", "anotherdb"})
		case "POST":
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"status": "created"})
		}
	})
	
	// Mock database operations
	mux.HandleFunc("/api/databases/", func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(r.URL.Path, "/")
		if len(parts) < 4 {
			http.Error(w, "Invalid path", http.StatusBadRequest)
			return
		}
		
		dbName := parts[3]
		if len(parts) > 4 {
			operation := parts[4]
			switch operation {
			case "freeze", "unfreeze":
				json.NewEncoder(w).Encode(map[string]string{"status": operation + "d"})
			case "dump":
				json.NewEncoder(w).Encode(map[string]string{"status": "dumped"})
			case "restore":
				json.NewEncoder(w).Encode(map[string]string{"status": "restored"})
			case "stats":
				stats := DatabaseStats{
					Name:       dbName,
					SizeBytes:  1024,
					TableCount: 2,
					UserCount:  3,
				}
				json.NewEncoder(w).Encode(stats)
			}
		} else if r.Method == "DELETE" {
			json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})
		}
	})
	
	// Mock users endpoints
	mux.HandleFunc("/api/users", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			users := []map[string]string{
				{"username": "user1", "role": "readonly", "database": "testdb"},
				{"username": "user2", "role": "readwrite", "database": "testdb"},
			}
			json.NewEncoder(w).Encode(users)
		case "POST":
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]string{"status": "created"})
		}
	})
	
	mux.HandleFunc("/api/users/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})
		}
	})
	
	server := httptest.NewServer(mux)
	
	cli := &CLI{
		baseURL:  server.URL,
		username: "admin",
		password: "admin123",
	}
	
	return cli, server
}

func TestMakeRequest(t *testing.T) {
	cli, server := setupTestCLI()
	defer server.Close()
	
	// Test GET request
	resp, err := cli.makeRequest("GET", "/api/databases", nil)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}
	
	// Test POST request with body
	reqBody := map[string]string{"test": "data"}
	resp, err = cli.makeRequest("POST", "/api/databases", reqBody)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("Expected status 201, got %d", resp.StatusCode)
	}
}

func TestCreateDatabase(t *testing.T) {
	cli, server := setupTestCLI()
	defer server.Close()
	
	// Capture output
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	os.Stdout = w
	
	cli.createDatabase("newdb", "dbadmin", "password123")
	
	w.Close()
	os.Stdout = oldStdout
	
	buf := make([]byte, 1024)
	n, err := r.Read(buf)
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("Failed to read output: %v", err)
	}
	output := string(buf[:n])
	
	if !strings.Contains(output, "Database 'newdb' created") {
		t.Errorf("Expected success message, got: %s", output)
	}
}

func TestListDatabases(t *testing.T) {
	cli, server := setupTestCLI()
	defer server.Close()
	
	// Capture output
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	os.Stdout = w
	
	cli.listDatabases()
	
	w.Close()
	os.Stdout = oldStdout
	
	buf := make([]byte, 1024)
	n, err := r.Read(buf)
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("Failed to read output: %v", err)
	}
	output := string(buf[:n])
	
	if !strings.Contains(output, "testdb") {
		t.Errorf("Expected 'testdb' in output, got: %s", output)
	}
	if !strings.Contains(output, "anotherdb") {
		t.Errorf("Expected 'anotherdb' in output, got: %s", output)
	}
}

func TestDeleteDatabase(t *testing.T) {
	cli, server := setupTestCLI()
	defer server.Close()
	
	// Capture output
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	os.Stdout = w
	
	cli.deleteDatabase("testdb")
	
	w.Close()
	os.Stdout = oldStdout
	
	buf := make([]byte, 1024)
	n, err := r.Read(buf)
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("Failed to read output: %v", err)
	}
	output := string(buf[:n])
	
	if !strings.Contains(output, "Database 'testdb' deleted") {
		t.Errorf("Expected success message, got: %s", output)
	}
}

func TestFreezeDatabase(t *testing.T) {
	cli, server := setupTestCLI()
	defer server.Close()
	
	// Capture output
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	os.Stdout = w
	
	cli.freezeDatabase("testdb")
	
	w.Close()
	os.Stdout = oldStdout
	
	buf := make([]byte, 1024)
	n, err := r.Read(buf)
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("Failed to read output: %v", err)
	}
	output := string(buf[:n])
	
	if !strings.Contains(output, "Database 'testdb' frozen") {
		t.Errorf("Expected success message, got: %s", output)
	}
}

func TestUnfreezeDatabase(t *testing.T) {
	cli, server := setupTestCLI()
	defer server.Close()
	
	// Capture output
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	os.Stdout = w
	
	cli.unfreezeDatabase("testdb")
	
	w.Close()
	os.Stdout = oldStdout
	
	buf := make([]byte, 1024)
	n, err := r.Read(buf)
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("Failed to read output: %v", err)
	}
	output := string(buf[:n])
	
	if !strings.Contains(output, "Database 'testdb' unfrozen") {
		t.Errorf("Expected success message, got: %s", output)
	}
}

func TestCreateUser(t *testing.T) {
	cli, server := setupTestCLI()
	defer server.Close()
	
	// Capture output
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	os.Stdout = w
	
	cli.createUser("newuser", "password", "readonly", "testdb")
	
	w.Close()
	os.Stdout = oldStdout
	
	buf := make([]byte, 1024)
	n, err := r.Read(buf)
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("Failed to read output: %v", err)
	}
	output := string(buf[:n])
	
	if !strings.Contains(output, "User 'newuser' created") {
		t.Errorf("Expected success message, got: %s", output)
	}
}

func TestListUsers(t *testing.T) {
	cli, server := setupTestCLI()
	defer server.Close()
	
	// Capture output
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	os.Stdout = w
	
	cli.listUsers()
	
	w.Close()
	os.Stdout = oldStdout
	
	buf := make([]byte, 1024)
	n, err := r.Read(buf)
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("Failed to read output: %v", err)
	}
	output := string(buf[:n])
	
	if !strings.Contains(output, "user1") {
		t.Errorf("Expected 'user1' in output, got: %s", output)
	}
	if !strings.Contains(output, "readonly") {
		t.Errorf("Expected 'readonly' in output, got: %s", output)
	}
}

func TestDeleteUser(t *testing.T) {
	cli, server := setupTestCLI()
	defer server.Close()
	
	// Capture output
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	os.Stdout = w
	
	cli.deleteUser("user1")
	
	w.Close()
	os.Stdout = oldStdout
	
	buf := make([]byte, 1024)
	n, err := r.Read(buf)
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("Failed to read output: %v", err)
	}
	output := string(buf[:n])
	
	if !strings.Contains(output, "User 'user1' deleted") {
		t.Errorf("Expected success message, got: %s", output)
	}
}

func TestGetDatabaseStats(t *testing.T) {
	cli, server := setupTestCLI()
	defer server.Close()
	
	// Capture output
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Failed to create pipe: %v", err)
	}
	os.Stdout = w
	
	cli.getDatabaseStats("testdb")
	
	w.Close()
	os.Stdout = oldStdout
	
	buf := make([]byte, 1024)
	n, err := r.Read(buf)
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("Failed to read output: %v", err)
	}
	output := string(buf[:n])
	
	if !strings.Contains(output, "Database: testdb") {
		t.Errorf("Expected database name in output, got: %s", output)
	}
	if !strings.Contains(output, "Size: 1024 bytes") {
		t.Errorf("Expected size in output, got: %s", output)
	}
	if !strings.Contains(output, "Tables: 2") {
		t.Errorf("Expected table count in output, got: %s", output)
	}
}