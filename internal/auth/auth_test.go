package auth

import (
	"testing"
)

func TestHashPassword(t *testing.T) {
	password := "testpassword123"
	hash, err := HashPassword(password)
	
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	
	if hash == "" {
		t.Fatal("Expected hash to be non-empty")
	}
	
	if hash == password {
		t.Fatal("Hash should not equal original password")
	}
}

func TestCheckPassword(t *testing.T) {
	password := "testpassword123"
	hash, _ := HashPassword(password)
	
	// Test correct password
	if !CheckPassword(password, hash) {
		t.Fatal("Expected password to match hash")
	}
	
	// Test incorrect password
	if CheckPassword("wrongpassword", hash) {
		t.Fatal("Expected wrong password to not match hash")
	}
}

func TestCheckPasswordWithInvalidHash(t *testing.T) {
	if CheckPassword("password", "invalid_hash") {
		t.Fatal("Expected invalid hash to return false")
	}
}