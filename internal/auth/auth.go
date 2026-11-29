package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/alexedwards/argon2id"
)

func HashPassword(password string) (string, error) {
	return argon2id.CreateHash(password, argon2id.DefaultParams)
}

func CheckPasswordHash(password, hash string) (bool, error) {
	return argon2id.ComparePasswordAndHash(password, hash)
}

func GetAPIKey(headers http.Header) (string, error) {
	auth := headers.Get("Authorization")
	if auth == "" {
		return "", errors.New("Authorization token empty")
	}
	result, found := strings.CutPrefix(auth, "ApiKey ")
	if !found {
		return "", errors.New("ApiKey missing")
	}
	trimmedResult := strings.TrimSpace(result)
	if trimmedResult == "" {
		return "", errors.New("Resulting token empty")
	}
	return trimmedResult, nil
}
