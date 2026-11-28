package auth

import (
	"net/http"
	"testing"
)

func TestValidBearerToken(t *testing.T) {
	headers := http.Header{}
	headers.Set("Authorization", "Bearer test-token")
	result, err := GetBearerToken(headers)
	if err != nil {
		t.Fatalf("Failed to extract bearer token: %v", err)
	}
	if result != "test-token" {
		t.Fatalf("Expected test-token got %s instead", result)
	}
}

func TestMissingBearerToken(t *testing.T) {
	headers := http.Header{}
	_, err := GetBearerToken(headers)
	if err == nil {
		t.Fatalf("Expected an error, got nil")
	}
}

func TestMissingBearerPrefix(t *testing.T) {
	headers := http.Header{}
	headers.Set("Authorization", "test-token")
	_, err := GetBearerToken(headers)
	if err == nil {
		t.Fatalf("Expected an error, got nil")
	}
}

func TestEmptyBearerToken(t *testing.T) {
	headers := http.Header{}
	headers.Set("Authorization", "Bearer   ")
	_, err := GetBearerToken(headers)
	if err == nil {
		t.Fatalf("Expected an error, got nil")
	}
}
