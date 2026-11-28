package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestValidJWT(t *testing.T) {
	userID := uuid.New()
	secret := "test-secret"
	expiresIn := (1 * time.Hour)
	token, err := MakeJWT(userID, secret, expiresIn)
	if err != nil {
		t.Fatalf("Failed to create JWT: %v", err)
	}
	validatedID, err := ValidateJWT(token, secret)
	if err != nil {
		t.Fatalf("Failed to validate JWL: %v", err)
	}
	if validatedID != userID {
		t.Fatalf("Expected user ID %v, got %v", userID, validatedID)
	}
}

func TestExpiredJWT(t *testing.T) {
	userID := uuid.New()
	secret := "test-secret"
	expiresIn := -(1 * time.Hour)
	token, err := MakeJWT(userID, secret, expiresIn)
	if err != nil {
		t.Fatalf("Failed to create JWT: %v", err)
	}
	_, err = ValidateJWT(token, secret)
	if err == nil {
		t.Fatalf("Expected expired token to be rejected, but validation succeeded")
	}
}

func TestWrongSecretJWT(t *testing.T) {
	userID := uuid.New()
	secret := "test-secret"
	expiresIn := (1 * time.Hour)
	token, err := MakeJWT(userID, secret, expiresIn)
	if err != nil {
		t.Fatalf("Failed to create JWT: %v", err)
	}
	_, err = ValidateJWT(token, "wrong-secret")
	if err == nil {
		t.Fatalf("Expected wrong token to be rejected, but validation succeeded")
	}
}
