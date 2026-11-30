# Stay Fit

A REST API for logging workouts. Users register, get an authentication token,
and record workouts with their exercises, sets, reps or durations, and weights.
Built with Go, the chi router, PostgreSQL, and goose migrations.

The [project guide](docs/stay-fit.md) describes the scope, architecture, and
API. The [development plan](docs/development-plan.md) lists known issues and
next steps.

## Install

Requirements:

- Go 1.25 or later.
- PostgreSQL on `localhost:5432` with the user `postgres` and the password
  `postgres`. The easiest way is [Docker Engine](https://docs.docker.com/engine/);
  the command below starts PostgreSQL in a container.

## Quick start

Start PostgreSQL:

```sh
docker run -d --name stay-fit-db \
  -e POSTGRES_PASSWORD=postgres \
  -p 5432:5432 postgres:17
```

Start the API. It runs the database migrations on startup:

```sh
go run . -port 8080
```

Check that it's up, register, and get a token:

```sh
curl http://localhost:8080/health

curl -H 'Content-Type: application/json' \
  -d '{"username":"ada","email":"ada@example.com","password":"change-me"}' \
  http://localhost:8080/users

curl -H 'Content-Type: application/json' \
  -d '{"username":"ada","password":"change-me"}' \
  http://localhost:8080/tokens/authentication
```

Use the `auth_token.plaintext` value from the last response as
`Authorization: Bearer <token>` for the workout endpoints.

## Commands

| Command | What it does |
| --- | --- |
| `go run . -port 8080` | Run migrations and start the API on the given port (default `8080`) |
| `go build -o stay-fit .` | Build the `stay-fit` binary |
| `go test ./...` | Run the tests; they need PostgreSQL and empty the workout tables |
| `go mod tidy` | Clean up `go.mod` and `go.sum` |

## When something goes wrong

| You see | It means |
| --- | --- |
| `connection refused` on startup | PostgreSQL isn't running on `localhost:5432`; start the container from Quick start |
| `password authentication failed for user "postgres"` | The database password isn't `postgres`; the connection string is fixed in `internal/store/databse.go` |
| `goose up:` errors | A migration failed; check the database state, or start from an empty database |
| `401` with `invalid authorization header` | Send `Authorization: Bearer <token>` with a token from `POST /tokens/authentication` |
| `401` with `token expired or invalid` | The token is wrong or older than 24 hours; get a new one |
| `401` with `you must be logged in to access this resource` | The request has no `Authorization` header |
| `address already in use` | Another process is using the port; pass another with `-port` |

## Develop

| Path | What |
| --- | --- |
| `main.go` | Reads the `-port` flag and starts the HTTP server |
| `internal/app/` | Wires the database, stores, handlers, and middleware together |
| `internal/routes/` | chi routes, public and authenticated |
| `internal/api/` | HTTP handlers for users, tokens, and workouts |
| `internal/store/` | PostgreSQL access for users, tokens, and workouts, plus the connection and migrations |
| `internal/middleware/` | Bearer token authentication and the signed-in user check |
| `internal/tokens/` | Random token generation and hashing |
| `internal/utils/` | JSON responses and URL parameter helpers |
| `migrations/` | goose SQL migrations, embedded into the binary |
| `docs/stay-fit.md` | Scope, architecture, API, and data model |
| `docs/development-plan.md` | Known issues and planned steps |
