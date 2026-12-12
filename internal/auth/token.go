// Package auth creates and checks API bearer tokens.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

const (
	// PrefixLength is the number of characters in the readable token prefix.
	PrefixLength = 12
	// Scheme is the text at the start of every token.
	Scheme = "sbs_"
	// secretBytes is the number of random bytes in a token secret.
	secretBytes = 32
)

// Generated is a new bearer token. The raw token is shown one time and is
// never stored.
type Generated struct {
	Hash   []byte
	Prefix string
	Raw    string
}

// Generate creates a new bearer token with a random secret.
func Generate() (Generated, error) {
	secret := make([]byte, secretBytes)
	if _, err := rand.Read(secret); err != nil {
		return Generated{}, fmt.Errorf("generate token: %w", err)
	}

	raw := Scheme + base64.RawURLEncoding.EncodeToString(secret)

	return Generated{
		Hash:   Hash(raw),
		Prefix: Prefix(raw),
		Raw:    raw,
	}, nil
}

// Hash returns the SHA-256 hash of a raw token.
func Hash(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))

	return sum[:]
}

// Prefix returns the readable prefix of a raw token.
func Prefix(raw string) string {
	if len(raw) <= PrefixLength {
		return raw
	}

	return raw[:PrefixLength]
}
