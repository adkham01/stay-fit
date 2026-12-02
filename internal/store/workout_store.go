package store

import (
	"database/sql"
	"errors"
	"time"
)

type Workout struct {
	ID              int            `json:"id"`
	UserID          int            `json:"user_id"`
	Title           string         `json:"title"`
	Description     string         `json:"description"`
	DurationMinutes int            `json:"duration_minutes"`
	CaloriesBurned  int            `json:"calories_burned"`
	Entries         []WorkoutEntry `json:"entries"`
	CreatedAt       time.Time      `json:"created_at"`
}

type WorkoutEntry struct {
	ID              int      `json:"id"`
	ExerciseName    string   `json:"exercise_name"`
	Sets            int      `json:"sets"`
	Reps            *int     `json:"reps"`
	DurationSeconds *int     `json:"duration_seconds"`
	Weight          *float64 `json:"weight"`
	Notes           string   `json:"notes"`
	OrderIndex      int      `json:"order_index"`
}

type PostgresWorkoutStore struct {
	db *sql.DB
}

func NewPostgresWorkoutStore(db *sql.DB) *PostgresWorkoutStore {
	return &PostgresWorkoutStore{db: db}
}

type WorkoutStore interface {
	CreateWorkout(*Workout) (*Workout, error)
	GetWorkoutByID(id int64) (*Workout, error)
	UpdateWorkout(*Workout) error
	DeleteWorkoutByID(id int64) error
	ListWorkoutsForUser(userID, limit, offset int) ([]*Workout, int, error)
}

const workoutColumns = `id, user_id, title, COALESCE(description, ''), duration_minutes,
	COALESCE(calories_burned, 0), created_at`

type scanner interface{ Scan(dest ...any) error }

func scanWorkout(row scanner, extra ...any) (*Workout, error) {
	w := &Workout{Entries: []WorkoutEntry{}}
	dest := append([]any{&w.ID, &w.UserID, &w.Title, &w.Description, &w.DurationMinutes, &w.CaloriesBurned, &w.CreatedAt}, extra...)
	return w, row.Scan(dest...)
}

func (pg *PostgresWorkoutStore) CreateWorkout(workout *Workout) (*Workout, error) {
	tx, err := pg.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	err = tx.QueryRow(`
		INSERT INTO workouts (user_id, title, description, duration_minutes, calories_burned)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at`,
		workout.UserID, workout.Title, workout.Description, workout.DurationMinutes, workout.CaloriesBurned,
	).Scan(&workout.ID, &workout.CreatedAt)
	if err != nil {
		return nil, err
	}
	if err := insertEntries(tx, workout); err != nil {
		return nil, err
	}
	return workout, tx.Commit()
}

func insertEntries(tx *sql.Tx, workout *Workout) error {
	for i := range workout.Entries {
		e := &workout.Entries[i]
		err := tx.QueryRow(`
			INSERT INTO workout_entries
				(workout_id, exercise_name, sets, reps, duration_seconds, weight, notes, order_index)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id`,
			workout.ID, e.ExerciseName, e.Sets, e.Reps, e.DurationSeconds, e.Weight, e.Notes, e.OrderIndex,
		).Scan(&e.ID)
		if err != nil {
			return err
		}
	}
	return nil
}

// GetWorkoutByID returns nil, nil when the workout doesn't exist.
func (pg *PostgresWorkoutStore) GetWorkoutByID(id int64) (*Workout, error) {
	w, err := scanWorkout(pg.db.QueryRow(`SELECT `+workoutColumns+` FROM workouts WHERE id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return w, pg.loadEntries(map[int]*Workout{w.ID: w})
}

func (pg *PostgresWorkoutStore) UpdateWorkout(workout *Workout) error {
	tx, err := pg.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.Exec(`
		UPDATE workouts
		SET title = $1, description = $2, duration_minutes = $3, calories_burned = $4, updated_at = NOW()
		WHERE id = $5`,
		workout.Title, workout.Description, workout.DurationMinutes, workout.CaloriesBurned, workout.ID)
	if err := requireRow(result, err); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM workout_entries WHERE workout_id = $1`, workout.ID); err != nil {
		return err
	}
	if err := insertEntries(tx, workout); err != nil {
		return err
	}
	return tx.Commit()
}

func (pg *PostgresWorkoutStore) DeleteWorkoutByID(id int64) error {
	return requireRow(pg.db.Exec(`DELETE FROM workouts WHERE id = $1`, id))
}

// requireRow returns sql.ErrNoRows when a statement affected no rows.
func requireRow(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		err = sql.ErrNoRows
	}
	return err
}

// ListWorkoutsForUser returns one page of a user's workouts, newest first,
// and the user's total number of workouts.
func (pg *PostgresWorkoutStore) ListWorkoutsForUser(userID, limit, offset int) ([]*Workout, int, error) {
	rows, err := pg.db.Query(`
		SELECT `+workoutColumns+`, count(*) OVER ()
		FROM workouts
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	workouts := []*Workout{}
	byID := map[int]*Workout{}
	total := 0
	for rows.Next() {
		w, err := scanWorkout(rows, &total)
		if err != nil {
			return nil, 0, err
		}
		workouts = append(workouts, w)
		byID[w.ID] = w
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	// count(*) OVER () has no row to ride on when the page is past the end.
	if len(workouts) == 0 && offset > 0 {
		err := pg.db.QueryRow(`SELECT count(*) FROM workouts WHERE user_id = $1`, userID).Scan(&total)
		return workouts, total, err
	}
	return workouts, total, pg.loadEntries(byID)
}

// loadEntries fills in the entries of every given workout with one query.
func (pg *PostgresWorkoutStore) loadEntries(byID map[int]*Workout) error {
	if len(byID) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(byID))
	for id := range byID {
		ids = append(ids, int64(id))
	}

	rows, err := pg.db.Query(`
		SELECT workout_id, id, exercise_name, sets, reps, duration_seconds, weight, COALESCE(notes, ''), order_index
		FROM workout_entries
		WHERE workout_id = ANY($1)
		ORDER BY workout_id, order_index`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var workoutID int
		var e WorkoutEntry
		err := rows.Scan(&workoutID, &e.ID, &e.ExerciseName, &e.Sets, &e.Reps, &e.DurationSeconds, &e.Weight, &e.Notes, &e.OrderIndex)
		if err != nil {
			return err
		}
		byID[workoutID].Entries = append(byID[workoutID].Entries, e)
	}
	return rows.Err()
}
