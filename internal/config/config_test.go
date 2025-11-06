package config

import (
	"os"
	"testing"
)

func TestLoadConfigFromFile(t *testing.T) {
	// Create temporary config file
	configContent := `
server:
  host: "localhost"
  port: 8080
  api_port: 8081
  metrics_port: 9090
  root_path: "/tmp/test"
  max_upload_size_mb: 100
superadmin:
  username: "admin"
  password: "admin123"
`
	tmpFile, err := os.CreateTemp("", "config_test_*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())
	
	tmpFile.WriteString(configContent)
	tmpFile.Close()
	
	cfg, err := Load(tmpFile.Name())
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	if cfg.Server.Host != "localhost" {
		t.Errorf("Expected host 'localhost', got '%s'", cfg.Server.Host)
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("Expected port 8080, got %d", cfg.Server.Port)
	}
	if cfg.SuperAdmin.Username != "admin" {
		t.Errorf("Expected username 'admin', got '%s'", cfg.SuperAdmin.Username)
	}
}

func TestLoadConfigWithEnvOverrides(t *testing.T) {
	// Set environment variables
	os.Setenv("SQLD_HOST", "0.0.0.0")
	os.Setenv("SQLD_PORT", "9000")
	os.Setenv("SQLD_SUPERADMIN_USERNAME", "testadmin")
	defer func() {
		os.Unsetenv("SQLD_HOST")
		os.Unsetenv("SQLD_PORT")
		os.Unsetenv("SQLD_SUPERADMIN_USERNAME")
	}()
	
	cfg, err := Load("nonexistent.yaml")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	if cfg.Server.Host != "0.0.0.0" {
		t.Errorf("Expected host '0.0.0.0', got '%s'", cfg.Server.Host)
	}
	if cfg.Server.Port != 9000 {
		t.Errorf("Expected port 9000, got %d", cfg.Server.Port)
	}
	if cfg.SuperAdmin.Username != "testadmin" {
		t.Errorf("Expected username 'testadmin', got '%s'", cfg.SuperAdmin.Username)
	}
}

func TestLoadConfigNonexistentFile(t *testing.T) {
	cfg, err := Load("nonexistent.yaml")
	if err != nil {
		t.Fatalf("Expected no error for nonexistent file, got %v", err)
	}
	
	// Should return config with zero values
	if cfg == nil {
		t.Fatal("Expected config to be non-nil")
	}
}