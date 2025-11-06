package database

import (
	"os"
	"testing"
)

func setupTestManager(t *testing.T) (*Manager, string) {
	tmpDir, err := os.MkdirTemp("", "sqld_test_*")
	if err != nil {
		t.Fatal(err)
	}
	
	manager := NewManager(tmpDir)
	return manager, tmpDir
}

func TestNewManager(t *testing.T) {
	manager, tmpDir := setupTestManager(t)
	defer os.RemoveAll(tmpDir)
	
	if manager == nil {
		t.Fatal("Expected manager to be non-nil")
	}
	
	if manager.rootPath != tmpDir {
		t.Errorf("Expected rootPath '%s', got '%s'", tmpDir, manager.rootPath)
	}
}

func TestCreateDatabase(t *testing.T) {
	manager, tmpDir := setupTestManager(t)
	defer os.RemoveAll(tmpDir)
	
	err := manager.CreateDatabase("testdb", "admin", "password123")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	// Database file creation is handled internally, check if it's in the list
	
	// Check if database is in list
	databases, err := manager.ListDatabases()
	if err != nil {
		t.Fatalf("Expected no error listing databases, got %v", err)
	}
	
	found := false
	for _, db := range databases {
		if db == "testdb" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Expected database 'testdb' to be in list")
	}
}

func TestDeleteDatabase(t *testing.T) {
	manager, tmpDir := setupTestManager(t)
	defer os.RemoveAll(tmpDir)
	
	// Create database first
	manager.CreateDatabase("testdb", "admin", "password123")
	
	err := manager.DeleteDatabase("testdb")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	// Check if database is removed from list
	databases, _ := manager.ListDatabases()
	for _, db := range databases {
		if db == "testdb" {
			t.Fatal("Expected database 'testdb' to be removed from list")
		}
	}
}

func TestCreateUser(t *testing.T) {
	manager, tmpDir := setupTestManager(t)
	defer os.RemoveAll(tmpDir)
	
	// Create database first
	manager.CreateDatabase("testdb", "admin", "password123")
	
	err := manager.CreateUser("testuser", "userpass", "readonly", "testdb")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	// Check if user can authenticate
	user, ok := manager.AuthenticateUser("testuser", "userpass")
	if !ok {
		t.Fatal("Expected user to authenticate successfully")
	}
	
	if user.Username != "testuser" {
		t.Errorf("Expected username 'testuser', got '%s'", user.Username)
	}
	if user.Role != "readonly" {
		t.Errorf("Expected role 'readonly', got '%s'", user.Role)
	}
	if user.Database != "testdb" {
		t.Errorf("Expected database 'testdb', got '%s'", user.Database)
	}
}

func TestAuthenticateUser(t *testing.T) {
	manager, tmpDir := setupTestManager(t)
	defer os.RemoveAll(tmpDir)
	
	manager.CreateDatabase("testdb", "admin", "password123")
	manager.CreateUser("testuser", "userpass", "readonly", "testdb")
	
	// Test correct credentials
	user, ok := manager.AuthenticateUser("testuser", "userpass")
	if !ok {
		t.Fatal("Expected authentication to succeed")
	}
	if user == nil {
		t.Fatal("Expected user to be non-nil")
	}
	
	// Test incorrect password
	_, ok = manager.AuthenticateUser("testuser", "wrongpass")
	if ok {
		t.Fatal("Expected authentication to fail with wrong password")
	}
	
	// Test nonexistent user
	_, ok = manager.AuthenticateUser("nonexistent", "password")
	if ok {
		t.Fatal("Expected authentication to fail for nonexistent user")
	}
}

func TestFreezeUnfreezeDatabase(t *testing.T) {
	manager, tmpDir := setupTestManager(t)
	defer os.RemoveAll(tmpDir)
	
	manager.CreateDatabase("testdb", "admin", "password123")
	
	// Test freeze
	err := manager.FreezeDatabase("testdb")
	if err != nil {
		t.Fatalf("Expected no error freezing database, got %v", err)
	}
	
	frozen, err := manager.IsDatabaseFrozen("testdb")
	if err != nil {
		t.Fatalf("Expected no error checking frozen status, got %v", err)
	}
	if !frozen {
		t.Fatal("Expected database to be frozen")
	}
	
	// Test unfreeze
	err = manager.UnfreezeDatabase("testdb")
	if err != nil {
		t.Fatalf("Expected no error unfreezing database, got %v", err)
	}
	
	frozen, err = manager.IsDatabaseFrozen("testdb")
	if err != nil {
		t.Fatalf("Expected no error checking frozen status, got %v", err)
	}
	if frozen {
		t.Fatal("Expected database to be unfrozen")
	}
}

func TestExecuteQuery(t *testing.T) {
	manager, tmpDir := setupTestManager(t)
	defer os.RemoveAll(tmpDir)
	
	manager.CreateDatabase("testdb", "admin", "password123")
	
	// Create a test table
	_, err := manager.ExecuteStatement("testdb", "CREATE TABLE test (id INTEGER, name TEXT)")
	if err != nil {
		t.Fatalf("Expected no error creating table, got %v", err)
	}
	
	// Insert test data
	_, err = manager.ExecuteStatement("testdb", "INSERT INTO test (id, name) VALUES (1, 'test')")
	if err != nil {
		t.Fatalf("Expected no error inserting data, got %v", err)
	}
	
	// Query data
	results, err := manager.ExecuteQuery("testdb", "SELECT * FROM test")
	if err != nil {
		t.Fatalf("Expected no error querying data, got %v", err)
	}
	
	if len(results) != 1 {
		t.Fatalf("Expected 1 result, got %d", len(results))
	}
	
	if results[0]["id"] != int64(1) {
		t.Errorf("Expected id 1, got %v", results[0]["id"])
	}
	if results[0]["name"] != "test" {
		t.Errorf("Expected name 'test', got %v", results[0]["name"])
	}
}

func TestGetDatabaseStats(t *testing.T) {
	manager, tmpDir := setupTestManager(t)
	defer os.RemoveAll(tmpDir)
	
	manager.CreateDatabase("testdb", "admin", "password123")
	manager.CreateUser("user1", "pass1", "readonly", "testdb")
	
	// Create a test table
	manager.ExecuteStatement("testdb", "CREATE TABLE test (id INTEGER, name TEXT)")
	
	stats, err := manager.GetDatabaseStats("testdb")
	if err != nil {
		t.Fatalf("Expected no error getting stats, got %v", err)
	}
	
	if stats.Name != "testdb" {
		t.Errorf("Expected name 'testdb', got '%s'", stats.Name)
	}
	if stats.SizeBytes <= 0 {
		t.Errorf("Expected size > 0, got %d", stats.SizeBytes)
	}
	if stats.TableCount != 1 {
		t.Errorf("Expected 1 table, got %d", stats.TableCount)
	}
	if stats.UserCount != 2 { // admin + user1
		t.Errorf("Expected 2 users, got %d", stats.UserCount)
	}
}