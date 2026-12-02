package store

import (
	"database/sql"
	"fmt"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v4/stdlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// defaultTestDatabaseURL points at the stay_fit_test database that
// docker/postgres/init.sql creates, so tests never touch the app's data.
const defaultTestDatabaseURL = "host=localhost user=postgres password=postgres dbname=stay_fit_test sslmode=disable"

func testDatabaseURL() string {
	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		return dsn
	}
	return defaultTestDatabaseURL
}

// setupTestDB connects to TEST_DATABASE_URL (or defaultTestDatabaseURL),
// migrates it, and empties the workout tables. It skips the test when the
// database can't be reached, so `go test ./...` works without PostgreSQL.
func setupTestDB(t *testing.T) *sql.DB {
	db, err := sql.Open("pgx", testDatabaseURL())
	if err != nil {
		t.Fatalf("Opening test db error: %v", err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		if os.Getenv("REQUIRE_TEST_DB") != "" {
			t.Fatalf("test database unavailable and REQUIRE_TEST_DB is set: %v", err)
		}
		t.Skipf("test database unavailable (start it with `just db`): %v", err)
	}

	// run the migrations for test db
	err = Migrate(db, "../../migrations")
	if err != nil {
		t.Fatalf("Migrating test db error: %v", err)
	}

	_, err = db.Exec(`TRUNCATE users, workouts, workout_entries, tokens CASCADE`)
	if err != nil {
		t.Fatalf("Truncating test db error: %v", err)
	}
	return db
}

func TestCreateWorkout(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	store := NewPostgresWorkoutStore(db)

	owner := createTestUser(t, db, "owner")

	tests := []struct {
		name    string
		workout *Workout
		wantErr bool
	}{
		{
			name: "valid workout",
			workout: &Workout{
				Title:           "push day",
				Description:     "upper body day",
				DurationMinutes: 60,
				CaloriesBurned:  200,
				Entries: []WorkoutEntry{
					{
						ExerciseName: "Bench press",
						Sets:         3,
						Reps:         IntPtr(10),
						Weight:       FloatPtr(135.5),
						Notes:        "warm up properly",
						OrderIndex:   1,
					},
				},
			},
			wantErr: false,
		},
		{
			name: "workout with invalid entries",
			workout: &Workout{
				Title:           "full body day",
				Description:     "complete workout",
				DurationMinutes: 90,
				CaloriesBurned:  500,
				Entries: []WorkoutEntry{
					{
						ExerciseName: "Plank",
						Sets:         3,
						Reps:         IntPtr(60),
						Notes:        "keep form",
						OrderIndex:   1,
					},
					{
						ExerciseName:    "squats",
						Sets:            4,
						Reps:            IntPtr(12),
						DurationSeconds: IntPtr(60),
						Weight:          FloatPtr(195.5),
						Notes:           "full depth",
						OrderIndex:      2,
					},
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.workout.UserID = owner.ID
			created, err := store.CreateWorkout(tt.workout)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.workout.Title, created.Title)
			assert.Equal(t, tt.workout.Description, created.Description)
			assert.Equal(t, tt.workout.DurationMinutes, created.DurationMinutes)
			assert.Equal(t, tt.workout.CaloriesBurned, created.CaloriesBurned)

			retrieved, err := store.GetWorkoutByID((int64)(created.ID))
			require.NoError(t, err)
			assert.Equal(t, created.ID, retrieved.ID)
			assert.Equal(t, len(tt.workout.Entries), len(retrieved.Entries))

			for i := range tt.workout.Entries {
				assert.Equal(t, tt.workout.Entries[i].ExerciseName, retrieved.Entries[i].ExerciseName)
				assert.Equal(t, tt.workout.Entries[i].Sets, retrieved.Entries[i].Sets)
				assert.Equal(t, tt.workout.Entries[i].OrderIndex, retrieved.Entries[i].OrderIndex)

			}
		})
	}
}
func IntPtr(i int) *int {
	return &i
}

func FloatPtr(f float64) *float64 {
	return &f
}

func TestGetAndDeleteWorkout(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	workouts := NewPostgresWorkoutStore(db)
	owner := createTestUser(t, db, "owner")

	created, err := workouts.CreateWorkout(&Workout{UserID: owner.ID, Title: "run", DurationMinutes: 30})
	require.NoError(t, err)
	id := int64(created.ID)

	got, err := workouts.GetWorkoutByID(id)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, owner.ID, got.UserID, "GetWorkoutByID returns the owner")

	require.NoError(t, workouts.DeleteWorkoutByID(id))

	got, err = workouts.GetWorkoutByID(id)
	require.NoError(t, err)
	assert.Nil(t, got, "a missing workout is nil, nil")

	assert.ErrorIs(t, workouts.DeleteWorkoutByID(id), sql.ErrNoRows)
}

func TestCreateWorkoutReturnsEntryIDs(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	owner := createTestUser(t, db, "owner")
	created, err := NewPostgresWorkoutStore(db).CreateWorkout(&Workout{
		UserID: owner.ID, Title: "t", DurationMinutes: 10,
		Entries: []WorkoutEntry{
			{ExerciseName: "a", Sets: 1, Reps: IntPtr(5), OrderIndex: 1},
			{ExerciseName: "b", Sets: 1, Reps: IntPtr(5), OrderIndex: 2},
		},
	})
	require.NoError(t, err)
	assert.NotZero(t, created.CreatedAt)
	require.Len(t, created.Entries, 2)
	assert.NotZero(t, created.Entries[0].ID)
	assert.NotZero(t, created.Entries[1].ID)
	assert.NotEqual(t, created.Entries[0].ID, created.Entries[1].ID)
}

func TestListWorkoutsForUser(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	workouts := NewPostgresWorkoutStore(db)
	alice := createTestUser(t, db, "alice")
	bob := createTestUser(t, db, "bob")

	for i := 1; i <= 5; i++ {
		_, err := workouts.CreateWorkout(&Workout{
			UserID: alice.ID, Title: fmt.Sprintf("w%d", i), DurationMinutes: 10,
			Entries: []WorkoutEntry{
				{ExerciseName: "second", Sets: 1, Reps: IntPtr(5), OrderIndex: 2},
				{ExerciseName: "first", Sets: 1, DurationSeconds: IntPtr(30), OrderIndex: 1},
			},
		})
		require.NoError(t, err)
	}
	_, err := workouts.CreateWorkout(&Workout{UserID: bob.ID, Title: "bob's", DurationMinutes: 10})
	require.NoError(t, err)
	// A row with NULL description and calories, as older rows may have.
	_, err = db.Exec(`INSERT INTO workouts (user_id, title, duration_minutes) VALUES ($1, 'nulls', 5)`, bob.ID)
	require.NoError(t, err)

	page, total, err := workouts.ListWorkoutsForUser(alice.ID, 2, 0)
	require.NoError(t, err)
	assert.Equal(t, 5, total)
	require.Len(t, page, 2)
	assert.Equal(t, "w5", page[0].Title, "newest first")
	assert.Equal(t, "w4", page[1].Title)
	require.Len(t, page[0].Entries, 2)
	assert.Equal(t, "first", page[0].Entries[0].ExerciseName, "entries in order_index order")

	page, total, err = workouts.ListWorkoutsForUser(alice.ID, 2, 4)
	require.NoError(t, err)
	assert.Equal(t, 5, total)
	require.Len(t, page, 1)
	assert.Equal(t, "w1", page[0].Title)

	page, total, err = workouts.ListWorkoutsForUser(alice.ID, 2, 10)
	require.NoError(t, err)
	assert.Equal(t, 5, total, "past the end still reports the total")
	assert.Empty(t, page)

	page, total, err = workouts.ListWorkoutsForUser(bob.ID, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, total, "only the user's own workouts")
	require.Len(t, page, 2)
	assert.Equal(t, "nulls", page[0].Title)
	assert.NotNil(t, page[0].Entries, "entries is [] rather than null")
}
