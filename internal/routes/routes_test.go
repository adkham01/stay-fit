package routes

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adkham01/stay_fit/internal/api"
	"github.com/adkham01/stay_fit/internal/app"
	"github.com/adkham01/stay_fit/internal/middleware"
	"github.com/adkham01/stay_fit/internal/store"
	"github.com/stretchr/testify/assert"
)

// The workout handlers assume a signed-in user, so every workout route must
// reject anonymous requests before reaching them (the nil stores would panic).
func TestWorkoutRoutesRequireUser(t *testing.T) {
	logger := log.New(io.Discard, "", 0)
	router := SetUpRoutes(&app.Application{
		WorkoutHandler: api.NewWorkoutHandler(nil, logger),
		UserHandler:    api.NewUserHandler(nil, logger),
		TokenHandler:   api.NewTokenHandler(nil, nil, logger),
		Middleware:     middleware.UserMiddleware{UserStore: store.UserStore(nil)},
	})

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/workouts"},
		{http.MethodPost, "/workouts"},
		{http.MethodGet, "/workouts/1"},
		{http.MethodPut, "/workouts/1"},
		{http.MethodDelete, "/workouts/1"},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(route.method, route.path, nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "%s %s", route.method, route.path)
	}
}
