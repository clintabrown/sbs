package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/clintabrown/sbs/internal/auth"
)

// TokenStore reads API tokens for authentication.
type TokenStore struct {
	tokens APITokenRepository
}

// NewTokenStore creates a token store.
func NewTokenStore(db Querier) TokenStore {
	return TokenStore{tokens: NewAPITokenRepository(db)}
}

// GetByHash returns the token with the hash.
// It reports a missing token as auth.ErrNotFound.
func (s TokenStore) GetByHash(ctx context.Context, hash []byte) (auth.Token, error) {
	token, err := s.tokens.GetByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return auth.Token{}, fmt.Errorf("get API token by hash: %w", auth.ErrNotFound)
		}

		return auth.Token{}, err
	}

	return auth.Token{
		CompanyID: token.CompanyID,
		ExpiresAt: token.ExpiresAt,
		RevokedAt: token.RevokedAt,
	}, nil
}
