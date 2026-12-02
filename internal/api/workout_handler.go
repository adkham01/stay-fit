package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/adkham01/stay_fit/internal/middleware"
	"github.com/adkham01/stay_fit/internal/store"
	"github.com/adkham01/stay_fit/internal/utils"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// Workout routes sit behind middleware.RequireUser, so the user is never anonymous.
type WorkoutHandler struct {
	workoutStore store.WorkoutStore
	logger       *log.Logger
}

func NewWorkoutHandler(workoutStore store.WorkoutStore, logger *log.Logger) *WorkoutHandler {
	return &WorkoutHandler{workoutStore: workoutStore, logger: logger}
}

// ownedWorkout loads the workout named in the URL and checks that the current
// user owns it. On failure it writes the response and returns nil.
func (wh *WorkoutHandler) ownedWorkout(w http.ResponseWriter, r *http.Request) *store.Workout {
	id, err := utils.ReadIdParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid workout id")
		return nil
	}
	workout, err := wh.workoutStore.GetWorkoutByID(id)
	switch {
	case err != nil:
		serverError(w, wh.logger, err)
	case workout == nil:
		writeError(w, http.StatusNotFound, "workout not found")
	case workout.UserID != middleware.GetUser(r).ID:
		writeError(w, http.StatusForbidden, "this workout belongs to another user")
	default:
		return workout
	}
	return nil
}

func (wh *WorkoutHandler) HandleGetWorkoutById(w http.ResponseWriter, r *http.Request) {
	if workout := wh.ownedWorkout(w, r); workout != nil {
		utils.WriteJson(w, http.StatusOK, utils.Envelope{"workout": workout})
	}
}

func (wh *WorkoutHandler) HandleCreateWorkout(w http.ResponseWriter, r *http.Request) {
	var workout store.Workout
	if err := json.NewDecoder(r.Body).Decode(&workout); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if errs := validateWorkout(&workout); len(errs) > 0 {
		writeValidationErrors(w, errs)
		return
	}

	workout.UserID = middleware.GetUser(r).ID
	created, err := wh.workoutStore.CreateWorkout(&workout)
	if err != nil {
		serverError(w, wh.logger, err)
		return
	}
	utils.WriteJson(w, http.StatusCreated, utils.Envelope{"workout": created})
}

func (wh *WorkoutHandler) HandleUpdateWorkout(w http.ResponseWriter, r *http.Request) {
	workout := wh.ownedWorkout(w, r)
	if workout == nil {
		return
	}

	var req struct {
		Title           *string              `json:"title"`
		Description     *string              `json:"description"`
		DurationMinutes *int                 `json:"duration_minutes"`
		CaloriesBurned  *int                 `json:"calories_burned"`
		Entries         []store.WorkoutEntry `json:"entries"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Title != nil {
		workout.Title = *req.Title
	}
	if req.Description != nil {
		workout.Description = *req.Description
	}
	if req.DurationMinutes != nil {
		workout.DurationMinutes = *req.DurationMinutes
	}
	if req.CaloriesBurned != nil {
		workout.CaloriesBurned = *req.CaloriesBurned
	}
	if req.Entries != nil {
		workout.Entries = req.Entries
	}
	if errs := validateWorkout(workout); len(errs) > 0 {
		writeValidationErrors(w, errs)
		return
	}

	if err := wh.workoutStore.UpdateWorkout(workout); err != nil {
		serverError(w, wh.logger, err)
		return
	}
	utils.WriteJson(w, http.StatusOK, utils.Envelope{"workout": workout})
}

func (wh *WorkoutHandler) HandleDeleteWorkoutById(w http.ResponseWriter, r *http.Request) {
	workout := wh.ownedWorkout(w, r)
	if workout == nil {
		return
	}
	if err := wh.workoutStore.DeleteWorkoutByID(int64(workout.ID)); err != nil {
		serverError(w, wh.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// HandleListWorkouts returns the user's workouts, newest first, paged by
// ?page (default 1) and ?page_size (default 20, at most 100).
func (wh *WorkoutHandler) HandleListWorkouts(w http.ResponseWriter, r *http.Request) {
	errs := fieldErrors{}
	page := min(queryInt(r, "page", 1, 0, errs), 1_000_000)
	pageSize := queryInt(r, "page_size", defaultPageSize, maxPageSize, errs)
	if len(errs) > 0 {
		writeValidationErrors(w, errs)
		return
	}

	workouts, total, err := wh.workoutStore.ListWorkoutsForUser(middleware.GetUser(r).ID, pageSize, (page-1)*pageSize)
	if err != nil {
		serverError(w, wh.logger, err)
		return
	}
	utils.WriteJson(w, http.StatusOK, utils.Envelope{
		"workouts": workouts,
		"metadata": utils.Envelope{
			"page":      page,
			"page_size": pageSize,
			"total":     total,
			"last_page": max(1, (total+pageSize-1)/pageSize),
		},
	})
}

// queryInt reads an optional query parameter that must be >= 1 and, if max > 0, <= max.
func queryInt(r *http.Request, name string, fallback, max int, errs fieldErrors) int {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	switch {
	case err != nil || n < 1:
		errs.add(name, "must be a positive integer")
	case max > 0 && n > max:
		errs.add(name, fmt.Sprintf("must be at most %d", max))
	default:
		return n
	}
	return fallback
}
