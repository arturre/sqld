package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gorilla/mux"
	"github.com/arturre/sqld/internal/config"
	"github.com/arturre/sqld/internal/database"
	ws "github.com/arturre/sqld/internal/websocket"
)

func setupTestServer(t *testing.T) (*Server, string) {
	tmpDir, err := os.MkdirTemp("", "sqld_server_test_*")
	if err != nil {
		t.Fatal(err)
	}
	
	cfg := &config.Config{}
	cfg.SuperAdmin.Username = "admin"
	cfg.SuperAdmin.Password = "admin123"
	cfg.Server.MaxUploadSizeMB = 10
	
	hub := ws.NewHub()
	go hub.Run()
	
	manager, err := database.NewManager(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	
	server := &Server{
		config:  cfg,
		manager: manager,
		hub:     hub,
	}
	
	return server, tmpDir
}

func TestHandleAuth(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	// Test superadmin auth
	reqBody := UserRequest{
		Username: "admin",
		Password: "admin123",
	}
	body, _ := json.Marshal(reqBody)
	
	req := httptest.NewRequest("POST", "/api/auth", bytes.NewBuffer(body))
	w := httptest.NewRecorder()
	
	server.handleAuth(w, req)
	
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
	
	var response map[string]interface{}
	json.NewDecoder(w.Body).Decode(&response)
	
	if response["status"] != "success" {
		t.Errorf("Expected status 'success', got '%v'", response["status"])
	}
	if response["role"] != "superadmin" {
		t.Errorf("Expected role 'superadmin', got '%v'", response["role"])
	}
}

func TestHandleCreateDatabase(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	reqBody := DatabaseRequest{
		Name:     "testdb",
		Username: "dbadmin",
		Password: "password123",
	}
	body, _ := json.Marshal(reqBody)
	
	req := httptest.NewRequest("POST", "/api/databases", bytes.NewBuffer(body))
	req.SetBasicAuth("admin", "admin123")
	w := httptest.NewRecorder()
	
	server.handleCreateDatabase(w, req)
	
	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d", w.Code)
	}
	
	// Verify database was created
	databases, _ := server.manager.ListDatabases()
	found := false
	for _, db := range databases {
		if db == "testdb" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Expected database 'testdb' to be created")
	}
}

func TestHandleListDatabases(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	// Create a test database
	server.manager.CreateDatabase("testdb", "admin", "password")
	
	req := httptest.NewRequest("GET", "/api/databases", nil)
	req.SetBasicAuth("admin", "admin123")
	w := httptest.NewRecorder()
	
	server.handleListDatabases(w, req)
	
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
	
	var databases []string
	json.NewDecoder(w.Body).Decode(&databases)
	
	if len(databases) != 1 {
		t.Errorf("Expected 1 database, got %d", len(databases))
	}
	if databases[0] != "testdb" {
		t.Errorf("Expected database 'testdb', got '%s'", databases[0])
	}
}

func TestHandleCreateUser(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	// Create database first
	server.manager.CreateDatabase("testdb", "dbadmin", "adminpass")
	
	reqBody := UserRequest{
		Username: "testuser",
		Password: "userpass",
		Role:     "readonly",
		Database: "testdb",
	}
	body, _ := json.Marshal(reqBody)
	
	req := httptest.NewRequest("POST", "/api/users", bytes.NewBuffer(body))
	req.SetBasicAuth("dbadmin", "adminpass")
	w := httptest.NewRecorder()
	
	server.handleCreateUser(w, req)
	
	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d", w.Code)
	}
	
	// Verify user was created
	user, ok := server.manager.AuthenticateUser("testuser", "userpass")
	if !ok {
		t.Fatal("Expected user to be created and authenticate")
	}
	if user.Role != "readonly" {
		t.Errorf("Expected role 'readonly', got '%s'", user.Role)
	}
}

func TestHandleQuery(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	// Create database and user
	server.manager.CreateDatabase("testdb", "admin", "password")
	server.manager.CreateUser("testuser", "userpass", "readonly", "testdb")
	
	// Create test table
	server.manager.ExecuteStatement("testdb", "CREATE TABLE test (id INTEGER, name TEXT)")
	server.manager.ExecuteStatement("testdb", "INSERT INTO test VALUES (1, 'test')")
	
	reqBody := QueryRequest{Query: "SELECT * FROM test"}
	body, _ := json.Marshal(reqBody)
	
	req := httptest.NewRequest("POST", "/db/testdb/query", bytes.NewBuffer(body))
	req.SetBasicAuth("testuser", "userpass")
	req = mux.SetURLVars(req, map[string]string{"database": "testdb"})
	w := httptest.NewRecorder()
	
	server.handleQuery(w, req)
	
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
	
	var results []map[string]interface{}
	json.NewDecoder(w.Body).Decode(&results)
	
	if len(results) != 1 {
		t.Errorf("Expected 1 result, got %d", len(results))
	}
}

func TestHandleExec(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	// Create database and user
	server.manager.CreateDatabase("testdb", "admin", "password")
	server.manager.CreateUser("testuser", "userpass", "readwrite", "testdb")
	
	reqBody := StatementRequest{Statement: "CREATE TABLE test (id INTEGER, name TEXT)"}
	body, _ := json.Marshal(reqBody)
	
	req := httptest.NewRequest("POST", "/db/testdb/exec", bytes.NewBuffer(body))
	req.SetBasicAuth("testuser", "userpass")
	req = mux.SetURLVars(req, map[string]string{"database": "testdb"})
	w := httptest.NewRecorder()
	
	server.handleExec(w, req)
	
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
	
	var response map[string]interface{}
	json.NewDecoder(w.Body).Decode(&response)
	
	if response["status"] != "success" {
		t.Errorf("Expected status 'success', got '%v'", response["status"])
	}
}

func TestAuthMiddleware(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	// Test handler that should be protected
	handler := server.authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	
	// Test without auth
	req := httptest.NewRequest("GET", "/api/databases", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	
	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401 without auth, got %d", w.Code)
	}
	
	// Test with correct auth
	req = httptest.NewRequest("GET", "/api/databases", nil)
	req.SetBasicAuth("admin", "admin123")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200 with correct auth, got %d", w.Code)
	}
}

func TestDbAuthMiddleware(t *testing.T) {
	server, tmpDir := setupTestServer(t)
	defer os.RemoveAll(tmpDir)
	
	// Create database and user
	server.manager.CreateDatabase("testdb", "admin", "password")
	server.manager.CreateUser("testuser", "userpass", "readonly", "testdb")
	
	handler := server.dbAuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	
	// Test with correct user for database
	req := httptest.NewRequest("POST", "/db/testdb/query", nil)
	req.SetBasicAuth("testuser", "userpass")
	req = mux.SetURLVars(req, map[string]string{"database": "testdb"})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200 with correct user, got %d", w.Code)
	}
	
	// Test frozen database
	server.manager.FreezeDatabase("testdb")
	req = httptest.NewRequest("POST", "/db/testdb/query", nil)
	req.SetBasicAuth("testuser", "userpass")
	req = mux.SetURLVars(req, map[string]string{"database": "testdb"})
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected status 503 for frozen database, got %d", w.Code)
	}
}