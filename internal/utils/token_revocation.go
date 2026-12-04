package utils

import (
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const defaultTokenRevocationTTL = 20 * time.Minute

type tokenRevocationEntry struct {
	validAfter time.Time
	expiresAt  time.Time
}

var userTokenValidAfter sync.Map

// InvalidateUserTokens marks all JWT access tokens issued before the current second
// for the given userID as invalid.
func InvalidateUserTokens(userID string, ttl ...time.Duration) {
	if userID == "" {
		return
	}
	now := time.Now().UTC()
	validAfter := time.Unix(now.Unix(), 0).UTC()
	SetUserTokensValidAfter(userID, validAfter, ttl...)
}

// SetUserTokensValidAfter sets a custom validAfter timestamp for a user's JWT access tokens.
func SetUserTokensValidAfter(userID string, validAfter time.Time, ttl ...time.Duration) {
	if userID == "" {
		return
	}
	entryTTL := defaultTokenRevocationTTL
	if len(ttl) > 0 && ttl[0] > 0 {
		entryTTL = ttl[0]
	}
	userTokenValidAfter.Store(userID, tokenRevocationEntry{
		validAfter: validAfter.UTC(),
		expiresAt:  time.Now().UTC().Add(entryTTL),
	})
}

// IsUserTokenRevoked reports whether an access token with the given IssuedAt timestamp
// was issued before the user's tokens_valid_after cutoff.
func IsUserTokenRevoked(userID string, issuedAt *jwt.NumericDate) bool {
	if userID == "" {
		return false
	}
	val, ok := userTokenValidAfter.Load(userID)
	if !ok {
		return false
	}
	entry, ok := val.(tokenRevocationEntry)
	if !ok {
		return false
	}
	if time.Now().UTC().After(entry.expiresAt) {
		userTokenValidAfter.Delete(userID)
		return false
	}
	if issuedAt == nil {
		return true
	}
	return issuedAt.Time.Unix() < entry.validAfter.Unix()
}

// ClearUserTokenInvalidation removes any stored invalidation entry for userID.
func ClearUserTokenInvalidation(userID string) {
	if userID == "" {
		return
	}
	userTokenValidAfter.Delete(userID)
}
