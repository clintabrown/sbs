package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/clintabrown/sbs/internal/domain"
)

var (
	// ErrInvalidToken reports a token that is missing, unknown, expired or revoked.
	ErrInvalidToken = errors.New("invalid token")
	// ErrNotFound reports a token that is not stored.
	ErrNotFound = errors.New("token not found")
)

// Token is the stored state of a bearer token.
type Token struct {
	CompanyID domain.CompanyID
	ExpiresAt *time.Time
	RevokedAt *time.Time
}

// Store reads bearer tokens by their hash.
type Store interface {
	GetByHash(ctx context.Context, hash []byte) (Token, error)
}

// Service authenticates bearer tokens.
type Service struct {
	now   func() time.Time
	store Store
}

// NewService creates an authentication service.
func NewService(store Store) Service {
	return Service{store: store, now: time.Now}
}

// NewServiceWithClock creates an authentication service with a clock for tests.
func NewServiceWithClock(store Store, now func() time.Time) Service {
	return Service{store: store, now: now}
}

// Authenticate returns the Company of a valid bearer token.
// It returns ErrInvalidToken for every reason that a token cannot be used.
func (s Service) Authenticate(ctx context.Context, raw string) (domain.CompanyID, error) {
	if raw == "" {
		return "", ErrInvalidToken
	}

	token, err := s.store.GetByHash(ctx, Hash(raw))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", ErrInvalidToken
		}

		return "", fmt.Errorf("authenticate token: %w", err)
	}

	if token.RevokedAt != nil {
		return "", ErrInvalidToken
	}

	if token.ExpiresAt != nil && !token.ExpiresAt.After(s.now()) {
		return "", ErrInvalidToken
	}

	return token.CompanyID, nil
}
