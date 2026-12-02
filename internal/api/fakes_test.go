package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/adkham01/stay_fit/internal/middleware"
	"github.com/adkham01/stay_fit/internal/store"
	"github.com/adkham01/stay_fit/internal/tokens"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
)

var testLogger = log.New(io.Discard, "", 0)

// fakeWorkoutStore keeps workouts in memory, keyed by ID.
type fakeWorkoutStore struct {
	workouts map[int64]*store.Workout
	nextID   int
	err      error // returned by every method when set
	deleted  []int64
}

func newFakeWorkoutStore(workouts ...*store.Workout) *fakeWorkoutStore {
	f := &fakeWorkoutStore{workouts: map[int64]*store.Workout{}, nextID: 1}
	for _, w := range workouts {
		f.workouts[int64(w.ID)] = w
		if w.ID >= f.nextID {
			f.nextID = w.ID + 1
		}
	}
	return f
}

func (f *fakeWorkoutStore) CreateWorkout(w *store.Workout) (*store.Workout, error) {
	if f.err != nil {
		return nil, f.err
	}
	w.ID = f.nextID
	f.nextID++
	f.workouts[int64(w.ID)] = w
	return w, nil
}

func (f *fakeWorkoutStore) GetWorkoutByID(id int64) (*store.Workout, error) {
	if f.err != nil {
		return nil, f.err
	}
	w, ok := f.workouts[id]
	if !ok {
		return nil, nil // matches PostgresWorkoutStore on sql.ErrNoRows
	}
	copied := *w
	return &copied, nil
}

func (f *fakeWorkoutStore) UpdateWorkout(w *store.Workout) error {
	if f.err != nil {
		return f.err
	}
	f.workouts[int64(w.ID)] = w
	return nil
}

func (f *fakeWorkoutStore) DeleteWorkoutByID(id int64) error {
	if f.err != nil {
		return f.err
	}
	if _, ok := f.workouts[id]; !ok {
		return sql.ErrNoRows
	}
	delete(f.workouts, id)
	f.deleted = append(f.deleted, id)
	return nil
}

// ListWorkoutsForUser returns newest (highest ID) first, like the real store.
func (f *fakeWorkoutStore) ListWorkoutsForUser(userID, limit, offset int) ([]*store.Workout, int, error) {
	if f.err != nil {
		return nil, 0, f.err
	}
	mine := []*store.Workout{}
	for _, w := range f.workouts {
		if w.UserID == userID {
			mine = append(mine, w)
		}
	}
	sort.Slice(mine, func(i, j int) bool { return mine[i].ID > mine[j].ID })
	total := len(mine)
	if offset >= total {
		return []*store.Workout{}, total, nil
	}
	return mine[offset:min(offset+limit, total)], total, nil
}

// fakeUserStore keeps users in memory, keyed by username.
type fakeUserStore struct {
	users     map[string]*store.User
	createErr error
	getErr    error
	created   []*store.User
}

func newFakeUserStore(users ...*store.User) *fakeUserStore {
	f := &fakeUserStore{users: map[string]*store.User{}}
	for _, u := range users {
		f.users[u.Username] = u
	}
	return f
}

func (f *fakeUserStore) CreateUser(u *store.User) error {
	if f.createErr != nil {
		return f.createErr
	}
	for _, existing := range f.users {
		if existing.Username == u.Username {
			return store.ErrDuplicateUsername
		}
		if existing.Email == u.Email {
			return store.ErrDuplicateEmail
		}
	}
	u.ID = len(f.users) + 1
	f.users[u.Username] = u
	f.created = append(f.created, u)
	return nil
}

func (f *fakeUserStore) GetUserByUsername(username string) (*store.User, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.users[username], nil // nil, nil when missing, like the Postgres store
}

func (f *fakeUserStore) UpdateUser(*store.User) error { return errors.New("not implemented") }

func (f *fakeUserStore) GetUserToken(string, string) (*store.User, error) {
	return nil, errors.New("not implemented")
}

// fakeTokenStore records the tokens it creates.
type fakeTokenStore struct {
	err     error
	created []*tokens.Token
}

func (f *fakeTokenStore) Insert(*tokens.Token) error { return f.err }

func (f *fakeTokenStore) CreateNewToken(userID int, ttl time.Duration, scope string) (*tokens.Token, error) {
	if f.err != nil {
		return nil, f.err
	}
	token, err := tokens.GenerateToken(userID, ttl, scope)
	if err != nil {
		return nil, err
	}
	f.created = append(f.created, token)
	return token, nil
}

func (f *fakeTokenStore) DeleteAllTokensForUser(int, string) error { return f.err }

// newRequest builds a request with an optional JSON body, a chi {id} URL
// parameter when id is not empty, and the given user in the context when user
// is not nil.
func newRequest(method, body, id string, user *store.User) *http.Request {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, "/", nil)
	} else {
		r = httptest.NewRequest(method, "/", strings.NewReader(body))
	}
	if id != "" {
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("id", id)
		r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
	}
	if user != nil {
		r = middleware.SetUser(r, user)
	}
	return r
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), "body: %s", rec.Body.String())
	return body
}
