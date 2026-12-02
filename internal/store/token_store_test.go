package store

import (
	"database/sql"
	"testing"
	"time"

	"github.com/adkham01/stay_fit/internal/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createTestUser(t *testing.T, db *sql.DB, username string) *User {
	t.Helper()
	user := &User{Username: username, Email: username + "@example.com"}
	require.NoError(t, user.PasswordHash.Set("secret"))
	require.NoError(t, NewPostgresUserStore(db).CreateUser(user))
	return user
}

func TestGetUserToken(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	users := NewPostgresUserStore(db)
	tokenStore := NewPostgresTokenStore(db)
	alice := createTestUser(t, db, "alice")

	valid, err := tokenStore.CreateNewToken(alice.ID, time.Hour, tokens.ScopeAuth)
	require.NoError(t, err)

	expired, err := tokens.GenerateToken(alice.ID, -time.Hour, tokens.ScopeAuth)
	require.NoError(t, err)
	require.NoError(t, tokenStore.Insert(expired))

	t.Run("valid token returns its user", func(t *testing.T) {
		user, err := users.GetUserToken(tokens.ScopeAuth, valid.Plaintext)
		require.NoError(t, err)
		require.NotNil(t, user)
		assert.Equal(t, alice.ID, user.ID)
		assert.Equal(t, "alice", user.Username)
	})

	t.Run("expired token returns no user", func(t *testing.T) {
		user, err := users.GetUserToken(tokens.ScopeAuth, expired.Plaintext)
		require.NoError(t, err)
		assert.Nil(t, user)
	})

	t.Run("made-up token returns no user", func(t *testing.T) {
		user, err := users.GetUserToken(tokens.ScopeAuth, "NOTAREALTOKEN")
		require.NoError(t, err)
		assert.Nil(t, user)
	})

	t.Run("wrong scope returns no user", func(t *testing.T) {
		user, err := users.GetUserToken("other-scope", valid.Plaintext)
		require.NoError(t, err)
		assert.Nil(t, user)
	})

	t.Run("deleted tokens stop working", func(t *testing.T) {
		require.NoError(t, tokenStore.DeleteAllTokensForUser(alice.ID, tokens.ScopeAuth))
		user, err := users.GetUserToken(tokens.ScopeAuth, valid.Plaintext)
		require.NoError(t, err)
		assert.Nil(t, user)
	})
}

func TestGetUserByUsername(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	users := NewPostgresUserStore(db)
	createTestUser(t, db, "alice")

	user, err := users.GetUserByUsername("alice")
	require.NoError(t, err)
	require.NotNil(t, user)
	ok, err := user.PasswordHash.Matches("secret")
	require.NoError(t, err)
	assert.True(t, ok)

	user, err = users.GetUserByUsername("nobody")
	require.NoError(t, err)
	assert.Nil(t, user)
}

func TestCreateNewTokenRemovesExpiredTokens(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	tokenStore := NewPostgresTokenStore(db)
	alice := createTestUser(t, db, "alice")
	bob := createTestUser(t, db, "bob")

	for _, userID := range []int{alice.ID, bob.ID} {
		expired, err := tokens.GenerateToken(userID, -time.Hour, tokens.ScopeAuth)
		require.NoError(t, err)
		require.NoError(t, tokenStore.Insert(expired))
	}

	_, err := tokenStore.CreateNewToken(alice.ID, time.Hour, tokens.ScopeAuth)
	require.NoError(t, err)

	count := func(userID int) (n int) {
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM tokens WHERE user_id = $1`, userID).Scan(&n))
		return n
	}
	assert.Equal(t, 1, count(alice.ID), "alice keeps only the new token")
	assert.Equal(t, 1, count(bob.ID), "other users' tokens are untouched")
}

func TestCreateUserDuplicates(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	users := NewPostgresUserStore(db)
	createTestUser(t, db, "alice")

	newUser := func(username, email string) *User {
		u := &User{Username: username, Email: email}
		require.NoError(t, u.PasswordHash.Set("secret123"))
		return u
	}

	assert.ErrorIs(t, users.CreateUser(newUser("alice", "other@example.com")), ErrDuplicateUsername)
	assert.ErrorIs(t, users.CreateUser(newUser("other", "alice@example.com")), ErrDuplicateEmail)
}
