-- PostgreSQL doesn't index foreign keys automatically.

-- +goose Up
CREATE INDEX IF NOT EXISTS workout_entries_workout_id_idx ON workout_entries (workout_id, order_index);
CREATE INDEX IF NOT EXISTS workouts_user_id_idx ON workouts (user_id);
CREATE INDEX IF NOT EXISTS tokens_user_id_scope_idx ON tokens (user_id, scope);

-- +goose Down
DROP INDEX IF EXISTS tokens_user_id_scope_idx;
DROP INDEX IF EXISTS workouts_user_id_idx;
DROP INDEX IF EXISTS workout_entries_workout_id_idx;
