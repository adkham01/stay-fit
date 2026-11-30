# Stay Fit: development plan

Status: The core API works: registration, token sign-in, and creating,
reading, updating, and deleting workouts. Step 1, security fixes, is next.

Date: 2026-11-30.

This plan lists the known issues in the current code and the steps to fix them
and grow the API. The [project guide](stay-fit.md) describes how the
application works today. The step sizes are relative, not time estimates.

## Table of contents

- [1. Known issues](#1-known-issues)
- [2. Development plan](#2-development-plan)
- [3. Decisions and open questions](#3-decisions-and-open-questions)
- [4. Later work](#4-later-work)

## 1. Known issues

| Issue | Where | Suggested fix | Step |
| --- | --- | --- | --- |
| Tokens are generated with `math/rand`, which isn't cryptographically secure | `internal/tokens/tokens.go` | Import `crypto/rand` instead; the `Read` call stays the same | 1 |
| `GET /workouts/{id}` returns any user's workout to any signed-in user | `WorkoutHandler.HandleGetWorkoutById` | Check the owner, as update and delete do | 1 |
| The database connection string, including the password, is hard-coded | `internal/store/databse.go` | Read a `DATABASE_URL` environment variable, with the current value as a local default | 2 |
| Tests connect to the same database as the app and run `TRUNCATE workouts, workout_entries CASCADE`, which deletes your local workouts | `internal/store/workout_store_test.go` | Use a separate test database, for example `dbname=stay_fit_test` | 2 |
| `DELETE` writes the `204` status twice, which logs `superfluous response.WriteHeader` | `WorkoutHandler.HandleDeleteWorkoutById` | Remove the extra `WriteJson` after `WriteHeader` | 3 |
| Error keys are uppercase `ERROR` in workout responses and lowercase `error` elsewhere | `internal/api/`, `internal/middleware/` | Use `error` everywhere | 3 |
| Every dependency in `go.mod` is marked `// indirect` and the list includes unused database drivers | `go.mod` | Run `go mod tidy` | 3 |
| The `database.go` file is named `databse.go` | `internal/store/` | Rename it | 3 |
| There's no way to list a user's workouts | `internal/routes/routes.go` | Add `GET /workouts` for the signed-in user | 4 |

## 2. Development plan

| Step | Delivers | Done when | Size |
| --- | --- | --- | --- |
| 1. Security fixes | Tokens from `crypto/rand`; owner check on `GET /workouts/{id}` | A user gets `403` for another user's workout, and tokens come from a secure source | S |
| 2. Configuration and test database | `DATABASE_URL` setting; a separate test database | The app and tests run against different databases, and no password is in the code | S |
| 3. Cleanup | Single `204` on delete, consistent `error` key, `go mod tidy`, renamed `database.go` | `go vet ./...` is clean and responses use one error format | S |
| 4. List workouts | `GET /workouts` for the signed-in user, with pagination and date filters | A user can page through their own workouts, newest first | M |
| 5. Handler tests | `httptest` tests for users, tokens, and workouts | Registration, sign-in, and every workout endpoint have passing tests, including auth failures | M |
| 6. Container workflow | Dockerfile for the API and Docker Compose with PostgreSQL | `docker compose up` starts the API and database, and migrations run on start | M |
| 7. Sign out and token refresh | `DELETE /tokens/authentication`; a way to renew a token before it expires | A signed-out token is rejected right away | M |
| 8. Weekly summaries | An endpoint with total time and calories per week | A user sees their weekly totals for a date range | M |

Dependencies: step 5 is easier after step 2, because tests need their own
database. Step 6 uses the `DATABASE_URL` setting from step 2. Steps 4, 7, and 8
are independent of each other.

## 3. Decisions and open questions

| Question | Current proposal | Needed by |
| --- | --- | --- |
| Configuration format | Environment variables only, loaded from a `.env` file in development with `godotenv` | Step 2 |
| Pagination style | `page` and `page_size` query parameters with a maximum page size | Step 4 |
| Token lifetime and refresh | Keep 24-hour tokens; decide whether refresh is worth adding or signing in again is enough | Step 7 |
| Week boundaries for summaries | Weeks start on Monday in the user's time zone; decide where the time zone comes from | Step 8 |

## 4. Later work

- A web or mobile frontend.
- Exercise templates and reusable workout plans.
- Progress charts per exercise, such as weight over time.
- Password reset by email.
- CI that runs `go vet` and the tests on every push.
