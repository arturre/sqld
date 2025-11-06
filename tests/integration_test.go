//go:build integration
// +build integration

package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

const (
	baseURL = "http://localhost:8080"
	apiURL  = "http://localhost:8081"
)

func TestFullWorkflow(t *testing.T) {
	// Wait for server to be ready
	if !waitForServer(baseURL+"/health/ready", 30*time.Second) {
		t.Skip("Server not available for integration tests")
	}
	
	// Test 1: Create database
	t.Run("CreateDatabase", func(t *testing.T) {
		reqBody := map[string]string{
			"name":     "integrationdb",
			"username": "dbadmin",
			"password": "admin123",
		}
		
		resp := makeAuthenticatedRequest(t, "POST", baseURL+"/api/databases", reqBody, "admin", "admin123")
		defer resp.Body.Close()
		
		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status 201, got %d", resp.StatusCode)
		}
	})
	
	// Test 2: List databases
	t.Run("ListDatabases", func(t *testing.T) {
		resp := makeAuthenticatedRequest(t, "GET", baseURL+"/api/databases", nil, "admin", "admin123")
		defer resp.Body.Close()
		
		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status 200, got %d", resp.StatusCode)
		}
		
		var databases []string
		json.NewDecoder(resp.Body).Decode(&databases)
		
		found := false
		for _, db := range databases {
			if db == "integrationdb" {
				found = true
				break
			}
		}
		if !found {
			t.Error("Expected 'integrationdb' in database list")
		}
	})
	
	// Test 3: Create user
	t.Run("CreateUser", func(t *testing.T) {
		reqBody := map[string]string{
			"username": "testuser",
			"password": "userpass",
			"role":     "readonly",
			"database": "integrationdb",
		}
		
		resp := makeAuthenticatedRequest(t, "POST", baseURL+"/api/users", reqBody, "dbadmin", "admin123")
		defer resp.Body.Close()
		
		if resp.StatusCode != http.StatusCreated {
			t.Errorf("Expected status 201, got %d", resp.StatusCode)
		}
	})
	
	// Test 4: Execute statement
	t.Run("ExecuteStatement", func(t *testing.T) {
		reqBody := map[string]string{
			"statement": "CREATE TABLE test_table (id INTEGER PRIMARY KEY, name TEXT)",
		}
		
		resp := makeAuthenticatedRequest(t, "POST", apiURL+"/db/integrationdb/exec", reqBody, "dbadmin", "admin123")
		defer resp.Body.Close()
		
		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status 200, got %d", resp.StatusCode)
		}
	})
	
	// Test 5: Query data
	t.Run("QueryData", func(t *testing.T) {
		reqBody := map[string]string{
			"query": "SELECT * FROM test_table",
		}
		
		resp := makeAuthenticatedRequest(t, "POST", apiURL+"/db/integrationdb/query", reqBody, "testuser", "userpass")
		defer resp.Body.Close()
		
		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status 200, got %d", resp.StatusCode)
		}
	})
	
	// Cleanup: Delete database
	t.Run("DeleteDatabase", func(t *testing.T) {
		resp := makeAuthenticatedRequest(t, "DELETE", baseURL+"/api/databases/integrationdb", nil, "admin", "admin123")
		defer resp.Body.Close()
		
		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status 200, got %d", resp.StatusCode)
		}
	})
}

func waitForServer(url string, timeout time.Duration) bool {
	client := &http.Client{Timeout: 1 * time.Second}
	deadline := time.Now().Add(timeout)
	
	for time.Now().Before(deadline) {
		resp, err := client.Get(url)
		if err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			return true
		}
		if resp != nil {
			resp.Body.Close()
		}
		time.Sleep(1 * time.Second)
	}
	return false
}

func makeAuthenticatedRequest(t *testing.T, method, url string, body interface{}, username, password string) *http.Response {
	var reqBody *bytes.Buffer
	if body != nil {
		jsonBody, _ := json.Marshal(body)
		reqBody = bytes.NewBuffer(jsonBody)
	} else {
		reqBody = bytes.NewBuffer(nil)
	}
	
	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		t.Fatalf("Failed to create request: %v", err)
	}
	
	req.SetBasicAuth(username, password)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Failed to make request: %v", err)
	}
	
	return resp
}