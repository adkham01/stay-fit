package store

import (
	"database/sql"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMigrateConcurrently starts several app instances' worth of migrations
// against one fresh database at the same time, as happens when more than one
// instance starts together. All must succeed and leave one clean schema.
func TestMigrateConcurrently(t *testing.T) {
	admin := setupTestDB(t)
	defer admin.Close()

	name := fmt.Sprintf("stay_fit_migrate_%d", rand.Uint32())
	_, err := admin.Exec("CREATE DATABASE " + name)
	require.NoError(t, err)
	t.Cleanup(func() { admin.Exec("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)") })

	dsn := testDatabaseURL() + " dbname=" + name

	const instances = 5
	var wg sync.WaitGroup
	errs := make([]error, instances)
	for i := range instances {
		wg.Add(1)
		go func() {
			defer wg.Done()
			db, err := sql.Open("pgx", dsn)
			if err != nil {
				errs[i] = err
				return
			}
			defer db.Close()
			errs[i] = Migrate(db, "../../migrations")
		}()
	}
	wg.Wait()

	for i, err := range errs {
		assert.NoError(t, err, "instance %d", i)
	}

	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	defer db.Close()
	var applied int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM goose_db_version WHERE version_id > 0`).Scan(&applied))
	files, err := filepath.Glob("../../migrations/*.sql")
	require.NoError(t, err)
	assert.Equal(t, len(files), applied, "each migration is recorded exactly once")
}
