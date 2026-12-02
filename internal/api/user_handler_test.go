package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adkham01/stay_fit/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandleRegisterUser(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		createErr  error
		wantStatus int
		wantField  string
	}{
		{name: "valid", body: `{"username":"alice","email":"alice@example.com","password":"secret123","bio":"hi"}`, wantStatus: http.StatusCreated},
		{name: "malformed json", body: `{"username":`, wantStatus: http.StatusBadRequest},
		{name: "missing username", body: `{"email":"alice@example.com","password":"secret123"}`, wantStatus: http.StatusBadRequest},
		{name: "username too long", body: `{"username":"` + strings.Repeat("a", 51) + `","email":"alice@example.com","password":"secret123"}`, wantStatus: http.StatusBadRequest, wantField: "username"},
		{name: "missing email", body: `{"username":"alice","password":"secret123"}`, wantStatus: http.StatusBadRequest},
		{name: "invalid email", body: `{"username":"alice","email":"not-an-email","password":"secret123"}`, wantStatus: http.StatusBadRequest},
		{name: "missing password", body: `{"username":"alice","email":"alice@example.com"}`, wantStatus: http.StatusBadRequest},
		{name: "password too short", body: `{"username":"alice","email":"alice@example.com","password":"short"}`, wantStatus: http.StatusBadRequest, wantField: "password"},
		{name: "password over 72 bytes", body: `{"username":"alice","email":"alice@example.com","password":"` + strings.Repeat("p", 73) + `"}`, wantStatus: http.StatusBadRequest, wantField: "password"},
		{name: "email too long", body: `{"username":"alice","email":"` + strings.Repeat("a", 40) + `@example.com","password":"secret123"}`, wantStatus: http.StatusBadRequest, wantField: "email"},
		{name: "display-name email", body: `{"username":"alice","email":"Alice <alice@example.com>","password":"secret123"}`, wantStatus: http.StatusBadRequest, wantField: "email"},
		{name: "blank username", body: `{"username":"   ","email":"alice@example.com","password":"secret123"}`, wantStatus: http.StatusBadRequest, wantField: "username"},
		{name: "duplicate username", body: `{"username":"taken","email":"new@example.com","password":"secret123"}`, wantStatus: http.StatusConflict},
		{name: "duplicate email", body: `{"username":"new","email":"taken@example.com","password":"secret123"}`, wantStatus: http.StatusConflict},
		{name: "store error", body: `{"username":"alice","email":"alice@example.com","password":"secret123"}`, createErr: errors.New("duplicate"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := newFakeUserStore(&store.User{ID: 1, Username: "taken", Email: "taken@example.com"})
			users.createErr = tt.createErr
			h := NewUserHandler(users, testLogger)

			rec := httptest.NewRecorder()
			h.HandleRegisterUser(rec, newRequest(http.MethodPost, tt.body, "", nil))

			assert.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			if tt.wantStatus != http.StatusCreated {
				assert.Empty(t, users.created)
				body := decode(t, rec)
				assert.NotEmpty(t, body["error"])
				if tt.wantField != "" {
					assert.Contains(t, body["fields"], tt.wantField)
				}
				return
			}

			require.Len(t, users.created, 1)
			created := users.created[0]
			assert.Equal(t, "alice", created.Username)
			assert.Equal(t, "alice@example.com", created.Email)
			assert.Equal(t, "hi", created.Bio)

			ok, err := created.PasswordHash.Matches("secret123")
			require.NoError(t, err)
			assert.True(t, ok, "stored password hash should match the submitted password")

			assert.NotContains(t, rec.Body.String(), "secret123", "response must not leak the password")
			user := decode(t, rec)["user"].(map[string]any)
			assert.Equal(t, "alice", user["username"])
			assert.NotContains(t, user, "_")
			assert.NotContains(t, user, "PasswordHash")
		})
	}
}
