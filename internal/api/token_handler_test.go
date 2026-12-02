package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adkham01/stay_fit/internal/store"
	"github.com/adkham01/stay_fit/internal/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandleCreateToken(t *testing.T) {
	alice := &store.User{ID: 7, Username: "alice"}
	require.NoError(t, alice.PasswordHash.Set("secret"))

	tests := []struct {
		name       string
		body       string
		tokenErr   error
		wantStatus int
	}{
		{name: "valid credentials", body: `{"username":"alice","password":"secret"}`, wantStatus: http.StatusOK},
		{name: "wrong password", body: `{"username":"alice","password":"nope"}`, wantStatus: http.StatusUnauthorized},
		{name: "unknown user", body: `{"username":"mallory","password":"secret"}`, wantStatus: http.StatusUnauthorized},
		{name: "malformed json", body: `not json`, wantStatus: http.StatusBadRequest},
		{name: "token store error", body: `{"username":"alice","password":"secret"}`, tokenErr: errors.New("db down"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokenStore := &fakeTokenStore{err: tt.tokenErr}
			h := NewTokenHandler(tokenStore, newFakeUserStore(alice), testLogger)

			rec := httptest.NewRecorder()
			h.HandleCreateToken(rec, newRequest(http.MethodPost, tt.body, "", nil))

			assert.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			if tt.wantStatus != http.StatusOK {
				assert.Empty(t, tokenStore.created)
				assert.NotEmpty(t, decode(t, rec)["error"])
				return
			}

			require.Len(t, tokenStore.created, 1)
			issued := tokenStore.created[0]
			assert.Equal(t, alice.ID, issued.UserID)
			assert.Equal(t, tokens.ScopeAuth, issued.Scope)

			authToken := decode(t, rec)["auth_token"].(map[string]any)
			assert.Equal(t, issued.Plaintext, authToken["plaintext"])
		})
	}
}

func TestHandleCreateTokenUserStoreError(t *testing.T) {
	users := newFakeUserStore()
	users.getErr = errors.New("db down")
	h := NewTokenHandler(&fakeTokenStore{}, users, testLogger)

	rec := httptest.NewRecorder()
	h.HandleCreateToken(rec, newRequest(http.MethodPost, `{"username":"alice","password":"secret"}`, "", nil))

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}
