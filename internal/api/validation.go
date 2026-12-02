package api

import (
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/adkham01/stay_fit/internal/store"
)

// Limits mirror the database schema, so bad input gets a 400 instead of a database error.
const (
	maxUsernameLen     = 50
	maxEmailLen        = 50
	minPasswordLen     = 8
	maxPasswordBytes   = 72 // bcrypt rejects longer passwords
	maxTitleLen        = 255
	maxExerciseNameLen = 50
	maxDurationMinutes = 24 * 60
	maxWeight          = 999.99 // DECIMAL(5,2)
	maxEntries         = 100
)

// fieldErrors maps a JSON field path, such as "entries[0].sets", to a message.
type fieldErrors map[string]string

func (f fieldErrors) add(field, msg string) {
	if _, exists := f[field]; !exists {
		f[field] = msg
	}
}

func validateRegistration(req *registerUserRequest) fieldErrors {
	errs := fieldErrors{}

	switch {
	case strings.TrimSpace(req.Username) == "":
		errs.add("username", "is required")
	case utf8.RuneCountInString(req.Username) > maxUsernameLen:
		errs.add("username", fmt.Sprintf("must be at most %d characters", maxUsernameLen))
	}

	switch {
	case req.Email == "":
		errs.add("email", "is required")
	case utf8.RuneCountInString(req.Email) > maxEmailLen:
		errs.add("email", fmt.Sprintf("must be at most %d characters", maxEmailLen))
	case !isEmail(req.Email):
		errs.add("email", "must be a valid email address")
	}

	switch {
	case req.Password == "":
		errs.add("password", "is required")
	case utf8.RuneCountInString(req.Password) < minPasswordLen:
		errs.add("password", fmt.Sprintf("must be at least %d characters", minPasswordLen))
	case len(req.Password) > maxPasswordBytes:
		errs.add("password", fmt.Sprintf("must be at most %d bytes", maxPasswordBytes))
	}

	return errs
}

// isEmail accepts "ada@example.com" but not "Ada <ada@example.com>" or "ada@localhost".
func isEmail(s string) bool {
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return false
	}
	at := strings.LastIndex(s, "@")
	return strings.Contains(s[at+1:], ".")
}

func validateWorkout(w *store.Workout) fieldErrors {
	errs := fieldErrors{}

	switch {
	case strings.TrimSpace(w.Title) == "":
		errs.add("title", "is required")
	case utf8.RuneCountInString(w.Title) > maxTitleLen:
		errs.add("title", fmt.Sprintf("must be at most %d characters", maxTitleLen))
	}

	if w.DurationMinutes < 1 || w.DurationMinutes > maxDurationMinutes {
		errs.add("duration_minutes", fmt.Sprintf("must be between 1 and %d", maxDurationMinutes))
	}
	if w.CaloriesBurned < 0 {
		errs.add("calories_burned", "must not be negative")
	}
	if len(w.Entries) > maxEntries {
		errs.add("entries", fmt.Sprintf("must have at most %d items", maxEntries))
		return errs
	}

	for i, e := range w.Entries {
		field := func(name string) string { return fmt.Sprintf("entries[%d].%s", i, name) }

		switch {
		case strings.TrimSpace(e.ExerciseName) == "":
			errs.add(field("exercise_name"), "is required")
		case utf8.RuneCountInString(e.ExerciseName) > maxExerciseNameLen:
			errs.add(field("exercise_name"), fmt.Sprintf("must be at most %d characters", maxExerciseNameLen))
		}
		if e.Sets < 1 {
			errs.add(field("sets"), "must be at least 1")
		}

		switch {
		case e.Reps == nil && e.DurationSeconds == nil:
			errs.add(field("reps"), "set reps or duration_seconds")
		case e.Reps != nil && e.DurationSeconds != nil:
			errs.add(field("reps"), "set reps or duration_seconds, not both")
		case e.Reps != nil && *e.Reps < 1:
			errs.add(field("reps"), "must be at least 1")
		case e.DurationSeconds != nil && *e.DurationSeconds < 1:
			errs.add(field("duration_seconds"), "must be at least 1")
		}

		if e.Weight != nil && (*e.Weight < 0 || *e.Weight > maxWeight) {
			errs.add(field("weight"), fmt.Sprintf("must be between 0 and %.2f", maxWeight))
		}
		if e.OrderIndex < 0 {
			errs.add(field("order_index"), "must not be negative")
		}
	}

	return errs
}
