package auth

import (
	"errors"
	"net/http"
	"strings"
)

func GetBearerToken(headers http.Header) (string, error) {
	auth := headers.Get("Authorization")
	if auth == "" {
		return "", errors.New("Authorization token empty")
	}
	result, found := strings.CutPrefix(auth, "Bearer ")
	if !found {
		return "", errors.New("Bearer missing")
	}
	trimmedResult := strings.TrimSpace(result)
	if trimmedResult == "" {
		return "", errors.New("Resulting token empty")
	}
	return trimmedResult, nil
}
