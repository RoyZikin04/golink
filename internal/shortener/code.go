package shortener

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strings"
)

const base62Alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

var (
	// ErrInvalidURL indicates the provided URL is empty or malformed.
	ErrInvalidURL = errors.New("url must be a valid http or https URL with a host")
	// ErrInvalidCode indicates a custom short code violates format or reserved rules.
	ErrInvalidCode = errors.New("custom_code must be 3-32 chars of [a-zA-Z0-9_-] and not a reserved path")
)

// GenerateCode returns a cryptographically random base62 string of the given length.
func GenerateCode(length int) (string, error) {
	if length <= 0 {
		return "", fmt.Errorf("code length must be positive, got %d", length)
	}

	max := big.NewInt(int64(len(base62Alphabet)))
	b := make([]byte, length)
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("generate random code: %w", err)
		}
		b[i] = base62Alphabet[n.Int64()]
	}
	return string(b), nil
}

// ValidateURL trims whitespace and ensures rawURL is a valid http or https URL with a host.
func ValidateURL(rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", ErrInvalidURL
	}

	u, err := url.ParseRequestURI(trimmed)
	if err != nil {
		return "", ErrInvalidURL
	}

	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", ErrInvalidURL
	}

	return trimmed, nil
}

// ValidateCustomCode checks length, allowed characters, whitespace, and reserved route names.
func ValidateCustomCode(code string) error {
	if code == "" || strings.TrimSpace(code) != code {
		return ErrInvalidCode
	}
	if len(code) < 3 || len(code) > 32 {
		return ErrInvalidCode
	}

	lower := strings.ToLower(code)
	if lower == "api" || lower == "health" || lower == "static" {
		return ErrInvalidCode
	}

	for i := 0; i < len(code); i++ {
		c := code[i]
		isLower := c >= 'a' && c <= 'z'
		isUpper := c >= 'A' && c <= 'Z'
		isDigit := c >= '0' && c <= '9'
		isSpecial := c == '-' || c == '_'
		if !isLower && !isUpper && !isDigit && !isSpecial {
			return ErrInvalidCode
		}
	}

	return nil
}
