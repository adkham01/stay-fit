package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adkham01/stay_fit/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	alice = &store.User{ID: 1, Username: "alice"}
	bob   = &store.User{ID: 2, Username: "bob"}
)

func aliceWorkout() *store.Workout {
	return &store.Workout{ID: 10, UserID: alice.ID, Title: "push day", DurationMinutes: 60, CaloriesBurned: 300}
}

func TestHandleGetWorkoutById(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		user       *store.User
		storeErr   error
		wantStatus int
	}{
		{name: "owner", id: "10", user: alice, wantStatus: http.StatusOK},
		{name: "other user is forbidden", id: "10", user: bob, wantStatus: http.StatusForbidden},
		{name: "not found", id: "99", user: alice, wantStatus: http.StatusNotFound},
		{name: "invalid id", id: "abc", user: alice, wantStatus: http.StatusBadRequest},
		{name: "store error", id: "10", user: alice, storeErr: errors.New("db down"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workouts := newFakeWorkoutStore(aliceWorkout())
			workouts.err = tt.storeErr
			h := NewWorkoutHandler(workouts, testLogger)

			rec := httptest.NewRecorder()
			h.HandleGetWorkoutById(rec, newRequest(http.MethodGet, "", tt.id, tt.user))

			assert.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			body := decode(t, rec)
			if tt.wantStatus != http.StatusOK {
				assert.NotEmpty(t, body["error"], "errors use the lowercase \"error\" key")
				assert.NotContains(t, body, "workout")
				return
			}
			workout := body["workout"].(map[string]any)
			assert.Equal(t, "push day", workout["title"])
		})
	}
}

func TestHandleCreateWorkout(t *testing.T) {
	body := `{"title":"leg day","duration_minutes":45,"calories_burned":400,
		"entries":[{"exercise_name":"squat","sets":5,"reps":5,"weight":100,"order_index":1}]}`

	tests := []struct {
		name       string
		body       string
		user       *store.User
		storeErr   error
		wantStatus int
	}{
		{name: "valid", body: body, user: alice, wantStatus: http.StatusCreated},
		{name: "user_id in body is ignored", body: `{"title":"leg day","user_id":2,"duration_minutes":45,"entries":[{"exercise_name":"squat","sets":5,"reps":5,"order_index":1}]}`, user: alice, wantStatus: http.StatusCreated},
		{name: "malformed json", body: `{"title":`, user: alice, wantStatus: http.StatusBadRequest},
		{name: "store error", body: body, user: alice, storeErr: errors.New("db down"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workouts := newFakeWorkoutStore()
			workouts.err = tt.storeErr
			h := NewWorkoutHandler(workouts, testLogger)

			rec := httptest.NewRecorder()
			h.HandleCreateWorkout(rec, newRequest(http.MethodPost, tt.body, "", tt.user))

			assert.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			if tt.wantStatus != http.StatusCreated {
				assert.Empty(t, workouts.workouts)
				return
			}

			require.Len(t, workouts.workouts, 1)
			created := workouts.workouts[1]
			assert.Equal(t, "leg day", created.Title)
			assert.Equal(t, tt.user.ID, created.UserID, "the workout belongs to the signed-in user")
			require.Len(t, created.Entries, 1)
			assert.Equal(t, "squat", created.Entries[0].ExerciseName)
		})
	}
}

func TestHandleUpdateWorkout(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		body       string
		user       *store.User
		wantStatus int
		wantTitle  string
	}{
		{name: "owner updates title", id: "10", body: `{"title":"new title"}`, user: alice, wantStatus: http.StatusOK, wantTitle: "new title"},
		{name: "other user is forbidden", id: "10", body: `{"title":"hacked"}`, user: bob, wantStatus: http.StatusForbidden, wantTitle: "push day"},
		{name: "not found", id: "99", body: `{"title":"x"}`, user: alice, wantStatus: http.StatusNotFound, wantTitle: "push day"},
		{name: "invalid id", id: "abc", body: `{"title":"x"}`, user: alice, wantStatus: http.StatusBadRequest, wantTitle: "push day"},
		{name: "malformed json", id: "10", body: `{"title":`, user: alice, wantStatus: http.StatusBadRequest, wantTitle: "push day"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workouts := newFakeWorkoutStore(aliceWorkout())
			h := NewWorkoutHandler(workouts, testLogger)

			rec := httptest.NewRecorder()
			h.HandleUpdateWorkout(rec, newRequest(http.MethodPut, tt.body, tt.id, tt.user))

			assert.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Equal(t, tt.wantTitle, workouts.workouts[10].Title)
		})
	}
}

func TestHandleUpdateWorkoutKeepsUnsetFields(t *testing.T) {
	workouts := newFakeWorkoutStore(aliceWorkout())
	h := NewWorkoutHandler(workouts, testLogger)

	rec := httptest.NewRecorder()
	h.HandleUpdateWorkout(rec, newRequest(http.MethodPut, `{"calories_burned":500}`, "10", alice))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	updated := workouts.workouts[10]
	assert.Equal(t, 500, updated.CaloriesBurned)
	assert.Equal(t, "push day", updated.Title)
	assert.Equal(t, 60, updated.DurationMinutes)
}

func TestHandleDeleteWorkoutById(t *testing.T) {
	tests := []struct {
		name        string
		id          string
		user        *store.User
		wantStatus  int
		wantDeleted bool
	}{
		{name: "owner deletes", id: "10", user: alice, wantStatus: http.StatusNoContent, wantDeleted: true},
		{name: "other user is forbidden", id: "10", user: bob, wantStatus: http.StatusForbidden},
		{name: "not found", id: "99", user: alice, wantStatus: http.StatusNotFound},
		{name: "invalid id", id: "abc", user: alice, wantStatus: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workouts := newFakeWorkoutStore(aliceWorkout())
			h := NewWorkoutHandler(workouts, testLogger)

			rec := httptest.NewRecorder()
			h.HandleDeleteWorkoutById(rec, newRequest(http.MethodDelete, "", tt.id, tt.user))

			assert.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			if tt.wantStatus == http.StatusNoContent {
				assert.Empty(t, rec.Body.String(), "204 responses have no body")
			}
			_, stillThere := workouts.workouts[10]
			assert.Equal(t, tt.wantDeleted, !stillThere)
		})
	}
}

func TestCreateWorkoutValidation(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantField string
	}{
		{name: "missing title", body: `{"duration_minutes":30,"entries":[]}`, wantField: "title"},
		{name: "blank title", body: `{"title":"  ","duration_minutes":30}`, wantField: "title"},
		{name: "zero duration", body: `{"title":"t","duration_minutes":0}`, wantField: "duration_minutes"},
		{name: "negative calories", body: `{"title":"t","duration_minutes":30,"calories_burned":-5}`, wantField: "calories_burned"},
		{name: "entry without name", body: `{"title":"t","duration_minutes":30,"entries":[{"sets":1,"reps":5}]}`, wantField: "entries[0].exercise_name"},
		{name: "entry with zero sets", body: `{"title":"t","duration_minutes":30,"entries":[{"exercise_name":"x","sets":0,"reps":5}]}`, wantField: "entries[0].sets"},
		{name: "entry with reps and duration", body: `{"title":"t","duration_minutes":30,"entries":[{"exercise_name":"x","sets":1,"reps":5,"duration_seconds":60}]}`, wantField: "entries[0].reps"},
		{name: "entry with neither reps nor duration", body: `{"title":"t","duration_minutes":30,"entries":[{"exercise_name":"x","sets":1}]}`, wantField: "entries[0].reps"},
		{name: "weight too large", body: `{"title":"t","duration_minutes":30,"entries":[{"exercise_name":"x","sets":1,"reps":5,"weight":1000}]}`, wantField: "entries[0].weight"},
		{name: "second entry is checked", body: `{"title":"t","duration_minutes":30,"entries":[{"exercise_name":"x","sets":1,"reps":5},{"exercise_name":"y","sets":1,"duration_seconds":-1}]}`, wantField: "entries[1].duration_seconds"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workouts := newFakeWorkoutStore()
			h := NewWorkoutHandler(workouts, testLogger)

			rec := httptest.NewRecorder()
			h.HandleCreateWorkout(rec, newRequest(http.MethodPost, tt.body, "", alice))

			assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Contains(t, decode(t, rec)["fields"], tt.wantField)
			assert.Empty(t, workouts.workouts, "invalid workouts are not stored")
		})
	}
}

func TestUpdateWorkoutValidation(t *testing.T) {
	workouts := newFakeWorkoutStore(aliceWorkout())
	h := NewWorkoutHandler(workouts, testLogger)

	rec := httptest.NewRecorder()
	h.HandleUpdateWorkout(rec, newRequest(http.MethodPut, `{"title":""}`, "10", alice))

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, decode(t, rec)["fields"], "title")
	assert.Equal(t, "push day", workouts.workouts[10].Title, "the stored workout is unchanged")
}

func TestHandleListWorkouts(t *testing.T) {
	seed := func() *fakeWorkoutStore {
		var ws []*store.Workout
		for i := 1; i <= 25; i++ {
			ws = append(ws, &store.Workout{ID: i, UserID: alice.ID, Title: fmt.Sprintf("w%d", i), DurationMinutes: 30})
		}
		ws = append(ws, &store.Workout{ID: 100, UserID: bob.ID, Title: "bob's", DurationMinutes: 30})
		return newFakeWorkoutStore(ws...)
	}

	tests := []struct {
		name       string
		query      string
		user       *store.User
		wantStatus int
		wantTitles []string // first and last on the page
		wantCount  int
		wantTotal  float64
		wantLast   float64
	}{
		{name: "first page, default size", query: "", user: alice, wantStatus: 200, wantTitles: []string{"w25", "w6"}, wantCount: 20, wantTotal: 25, wantLast: 2},
		{name: "second page", query: "?page=2", user: alice, wantStatus: 200, wantTitles: []string{"w5", "w1"}, wantCount: 5, wantTotal: 25, wantLast: 2},
		{name: "custom page size", query: "?page=3&page_size=10", user: alice, wantStatus: 200, wantTitles: []string{"w5", "w1"}, wantCount: 5, wantTotal: 25, wantLast: 3},
		{name: "past the end", query: "?page=9", user: alice, wantStatus: 200, wantCount: 0, wantTotal: 25, wantLast: 2},
		{name: "only your own workouts", query: "", user: bob, wantStatus: 200, wantTitles: []string{"bob's", "bob's"}, wantCount: 1, wantTotal: 1, wantLast: 1},
		{name: "page 0", query: "?page=0", user: alice, wantStatus: 400},
		{name: "page not a number", query: "?page=abc", user: alice, wantStatus: 400},
		{name: "page size too large", query: "?page_size=101", user: alice, wantStatus: 400},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewWorkoutHandler(seed(), testLogger)
			req := newRequest(http.MethodGet, "", "", tt.user)
			req.URL.RawQuery = strings.TrimPrefix(tt.query, "?")

			rec := httptest.NewRecorder()
			h.HandleListWorkouts(rec, req)

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			if tt.wantStatus != 200 {
				return
			}
			body := decode(t, rec)
			list := body["workouts"].([]any)
			require.Len(t, list, tt.wantCount)
			if len(tt.wantTitles) == 2 {
				assert.Equal(t, tt.wantTitles[0], list[0].(map[string]any)["title"])
				assert.Equal(t, tt.wantTitles[1], list[len(list)-1].(map[string]any)["title"])
			}
			meta := body["metadata"].(map[string]any)
			assert.Equal(t, tt.wantTotal, meta["total"])
			assert.Equal(t, tt.wantLast, meta["last_page"])
		})
	}
}
