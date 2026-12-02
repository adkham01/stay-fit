package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adkham01/stay_fit/internal/store"
	"github.com/stretchr/testify/assert"
)

type fakeUserStore struct {
	store.UserStore
	users map[string]*store.User // token plaintext -> user
	err   error
}

func (f *fakeUserStore) GetUserToken(scope, token string) (*store.User, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.users[token], nil
}

func TestAuthenticate(t *testing.T) {
	alice := &store.User{ID: 1, Username: "alice"}

	tests := []struct {
		name       string
		header     string
		storeErr   error
		wantStatus int
		wantUser   *store.User
	}{
		{name: "no header is anonymous", header: "", wantStatus: http.StatusOK, wantUser: store.AnonymousUser},
		{name: "valid token", header: "Bearer good", wantStatus: http.StatusOK, wantUser: alice},
		{name: "unknown token", header: "Bearer bad", wantStatus: http.StatusUnauthorized},
		{name: "wrong scheme", header: "Basic good", wantStatus: http.StatusUnauthorized},
		{name: "missing token", header: "Bearer", wantStatus: http.StatusUnauthorized},
		{name: "extra parts", header: "Bearer good extra", wantStatus: http.StatusUnauthorized},
		{name: "store error", header: "Bearer good", storeErr: errors.New("db down"), wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			um := &UserMiddleware{UserStore: &fakeUserStore{
				users: map[string]*store.User{"good": alice},
				err:   tt.storeErr,
			}}

			var gotUser *store.User
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotUser = GetUser(r)
			})

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()
			um.Authenticate(next).ServeHTTP(rec, req)

			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, "Authorization", rec.Header().Get("Vary"))
			assert.Same(t, tt.wantUser, gotUser)
		})
	}
}

func TestRequireUser(t *testing.T) {
	um := &UserMiddleware{}
	called := false
	handler := um.RequireUser(func(w http.ResponseWriter, r *http.Request) { called = true })

	rec := httptest.NewRecorder()
	handler(rec, SetUser(httptest.NewRequest(http.MethodGet, "/", nil), store.AnonymousUser))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.False(t, called)

	rec = httptest.NewRecorder()
	handler(rec, SetUser(httptest.NewRequest(http.MethodGet, "/", nil), &store.User{ID: 1}))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, called)
}

func TestGetUserPanicsWithoutUser(t *testing.T) {
	assert.Panics(t, func() { GetUser(httptest.NewRequest(http.MethodGet, "/", nil)) })
}

func TestAuthenticateSchemeIsCaseInsensitive(t *testing.T) {
	alice := &store.User{ID: 1}
	um := &UserMiddleware{UserStore: &fakeUserStore{users: map[string]*store.User{"good": alice}}}
	var got *store.User
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = GetUser(r) })

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "bearer good")
	rec := httptest.NewRecorder()
	um.Authenticate(next).ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Same(t, alice, got)
}
