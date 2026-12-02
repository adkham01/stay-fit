package tokens

import (
	"crypto/sha256"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateToken(t *testing.T) {
	before := time.Now()
	token, err := GenerateToken(42, time.Hour, ScopeAuth)
	require.NoError(t, err)

	assert.Equal(t, 42, token.UserID)
	assert.Equal(t, ScopeAuth, token.Scope)
	assert.WithinDuration(t, before.Add(time.Hour), token.Expiry, time.Second)

	// 32 random bytes, base32 without padding, is 52 characters.
	assert.Len(t, token.Plaintext, 52)

	want := sha256.Sum256([]byte(token.Plaintext))
	assert.Equal(t, want[:], token.Hash)
}

func TestGenerateTokenIsUnique(t *testing.T) {
	seen := make(map[string]bool)
	for range 100 {
		token, err := GenerateToken(1, time.Hour, ScopeAuth)
		require.NoError(t, err)
		require.False(t, seen[token.Plaintext], "duplicate token generated")
		seen[token.Plaintext] = true
	}
}
