# Stay Fit: project guide

Status: Working API. Registration, token sign-in, and creating, reading,
updating, and deleting workouts work. Known issues and next steps are in the
[development plan](development-plan.md).

Date: 2026-11-30.

The application is the backend for a workout log. A user records each workout
with a title, description, duration, and calories burned, plus an ordered list
of exercises. Each exercise has sets and either reps or a duration, and an
optional weight.

The stack is Go 1.25 with the standard `net/http` server, the chi v5 router,
PostgreSQL through `pgx`, goose for migrations, and bcrypt for passwords. There
is no web framework or ORM: handlers call stores that run SQL directly.

## Table of contents

- [1. Scope](#1-scope)
- [2. Where the application sits](#2-where-the-application-sits)
- [3. User flows and API](#3-user-flows-and-api)
- [4. Data model](#4-data-model)
- [5. Known issues and next steps](#5-known-issues-and-next-steps)

## 1. Scope

The application:

- Registers users with a username, email, password, and optional bio.
- Issues authentication tokens that last 24 hours.
- Lets a signed-in user create, read, update, and delete workouts with their
  exercise entries.
- Allows only a workout's owner to update or delete it.
- Validates registration input and enforces that each exercise has either reps
  or a duration, not both.
- Reports its status on `GET /health`.

It does not include listing a user's workouts, signing out, password reset,
a frontend, or deployment files.

## 2. Where the application sits

- `main.go` starts an `http.Server` on the `-port` flag (default `8080`) with
  read, write, and idle timeouts.
- `app.NewApplication` opens PostgreSQL, runs the embedded goose migrations,
  and builds the stores, handlers, and middleware.
- The connection string comes from `DATABASE_URL` (see
  `internal/store/database.go`). Migrations hold a PostgreSQL advisory lock,
  so several instances can start together.
- Authentication uses opaque tokens, not JWTs. `POST /tokens/authentication`
  checks the password with bcrypt, creates a random 32-byte token, stores its SHA-256
  hash in the `tokens` table, and returns the plaintext once.
- `middleware.Authenticate` reads `Authorization: Bearer <token>`, looks up the
  user by the token's hash, and stores the user in the request context.
  Requests without a header continue as an anonymous user.
  `middleware.RequireUser` rejects anonymous users with `401`.
- Responses are JSON objects keyed by `workout`, `workouts`, `user`,
  `auth_token`, or `error`. Invalid input returns `400` with
  `{"error": "validation failed", "fields": {"entries[0].reps": "..."}}`;
  a taken username or email returns `409`.

| Component | Output |
| --- | --- |
| API | `stay-fit` binary from `go build -o stay-fit .`, with migrations embedded |
| Database | PostgreSQL database `postgres` on `localhost:5432` |

## 3. User flows and API

| User | Flow | Main behavior |
| --- | --- | --- |
| Visitor | Register | `POST /users` creates an account |
| User | Sign in | `POST /tokens/authentication` returns a 24-hour token |
| User | Log a workout | `POST /workouts` with its entries |
| User | List their workouts | `GET /workouts?page=1&page_size=20` |
| User | View, edit, or remove a workout | `GET`, `PUT`, or `DELETE /workouts/{id}` |

| Method and path | Auth | What it does |
| --- | --- | --- |
| `GET /health` | None | Returns `Status is available` |
| `POST /users` | None | Registers a user; returns `201` with the user |
| `POST /tokens/authentication` | None | Returns `{"auth_token": {"plaintext": "...", "expiry": "..."}}` |
| `GET /workouts` | Token | The user's workouts, newest first, with `metadata` (`page`, `page_size`, `total`, `last_page`); `page_size` at most 100 |
| `POST /workouts` | Token | Creates a workout for the signed-in user; returns `201` |
| `GET /workouts/{id}` | Token, owner | Returns a workout with its entries |
| `PUT /workouts/{id}` | Token, owner | Updates the fields given and replaces the entries |
| `DELETE /workouts/{id}` | Token, owner | Deletes the workout and its entries; returns `204` |

Example workout body:

```json
{
  "title": "Leg day",
  "description": "Squats and a cool-down",
  "duration_minutes": 60,
  "calories_burned": 450,
  "entries": [
    {"exercise_name": "Squat", "sets": 4, "reps": 8, "weight": 80.0, "order_index": 1},
    {"exercise_name": "Plank", "sets": 3, "duration_seconds": 60, "order_index": 2}
  ]
}
```

## 4. Data model

The goose migrations in `migrations/` create these tables:

| Table | Columns | Notes |
| --- | --- | --- |
| `users` | `id`, `username` (unique), `email` (unique), `password_hash`, `bio`, `created_at`, `updated_at` | Passwords hashed with bcrypt, cost 12 |
| `workouts` | `id`, `user_id`, `title`, `description`, `duration_minutes`, `calories_burned`, `created_at`, `updated_at` | `user_id` added in migration 0005; deleted with its user |
| `workout_entries` | `id`, `workout_id`, `exercise_name`, `sets`, `reps`, `duration_seconds`, `weight`, `notes`, `order_index`, `created_at` | A check constraint requires exactly one of `reps` and `duration_seconds`; deleted with its workout |
| `tokens` | `hash`, `user_id`, `expiry`, `scope` | SHA-256 of the token; scope `authentication` |

## 5. Known issues and next steps

The [development plan](development-plan.md) lists the known issues and the
steps planned to fix them and extend the API.
