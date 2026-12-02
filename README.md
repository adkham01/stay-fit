# Stay Fit

A REST API for logging workouts. Users register, get an authentication token,
and record workouts with their exercises, sets, reps or durations, and weights.
Built with Go, the chi router, PostgreSQL, and goose migrations.

The [project guide](docs/stay-fit.md) describes the scope, architecture, and
API. The [development plan](docs/development-plan.md) lists known issues and
next steps.

## Install

Requirements:

- [Docker Engine](https://docs.docker.com/engine/) with Docker Compose.
- [just](https://github.com/casey/just), to run the recipes in the `Justfile`
  (optional; each recipe is a plain command you can run yourself).
- Go 1.25 or later, to run the API or the tests outside Docker.

## Quick start

Start the API and PostgreSQL (`postgres:17-alpine`) in Docker. The API runs
the database migrations on startup:

```sh
just up        # or: docker compose up -d --build
```

To run the API with `go run` instead, start only the database:

```sh
just run       # starts the db container, then: go run . -port 8080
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

Run `just` to list every recipe.

| Command | What it does |
| --- | --- |
| `just up` / `just down` | Build and start, or stop, the API and database containers |
| `just reset` | Stop the containers and delete the database volume |
| `just logs` | Follow the API logs |
| `just db` | Start only PostgreSQL and wait until it accepts connections |
| `just run port=8080` | Start the database, then run the API locally |
| `just test` | Start the database and run every test, including the store tests |
| `just test-unit` | Run the tests without a database; the store tests that need one are skipped |
| `just lint` | Run `go vet` and check `gofmt` |
| `just psql` | Open `psql` in the database container |

### Configuration

| Variable | Default | Used by |
| --- | --- | --- |
| `DATABASE_URL` | `host=localhost user=postgres password=postgres dbname=postgres sslmode=disable` | The API |
| `TEST_DATABASE_URL` | Same, with `dbname=stay_fit_test` | The store tests, which empty its tables |
| `DB_MAX_OPEN_CONNS` | `25` | Connections per API instance; keep instances × this below PostgreSQL's `max_connections` (100) |
| `DB_MAX_IDLE_CONNS` | Same as `DB_MAX_OPEN_CONNS` | Idle connections kept open per instance |
| `API_PORT`, `DB_PORT` | `8080`, `5432` | Host ports published by `compose.yaml` |

The `stay_fit_test` database is created by `docker/postgres/init.sql` when the
database volume is first created. If your volume is older, run `just reset`.

## Kubernetes

`k8s/` is a Kustomize base: a `stay-fit` namespace, PostgreSQL
(`postgres:17-alpine`) with a 1 GiB volume, and two API replicas behind a
ClusterIP service.

```sh
just k8s-image     # build the image and import it into this node's containerd
just k8s-apply     # create k8s/db.env if missing, apply, wait for rollouts
just k8s-forward   # http://localhost:8080 -> the API service
```

- The cluster needs a default StorageClass. On a bare kubeadm cluster, install
  [local-path-provisioner](https://github.com/rancher/local-path-provisioner)
  and mark it as the default.
- `just k8s-image` only loads the image on the current node. For several
  nodes, push to a registry and change `images` in `k8s/kustomization.yaml`.
- Credentials live in the gitignored `k8s/db.env`, created with a random
  password on first apply. Changing it later doesn't change it in an existing
  database volume.
- Replicas can start together: migrations take an advisory lock. Keep
  replicas × `DB_MAX_OPEN_CONNS` under PostgreSQL's 100 connections.

## When something goes wrong

| You see | It means |
| --- | --- |
| `connection refused` on startup | PostgreSQL isn't running on `localhost:5432`; run `just db` |
| `password authentication failed for user "postgres"` | Your database password isn't `postgres`; set `DATABASE_URL` |
| `database "stay_fit_test" does not exist` | The volume predates the init script; run `just reset`, then `just db` |
| `docker-credential-desktop: executable file not found` | `~/.docker/config.json` names a credential helper that isn't installed; remove its `credsStore` line |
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
| `Dockerfile`, `compose.yaml` | API image and the API plus PostgreSQL stack |
| `docker/postgres/init.sql` | Creates the `stay_fit_test` database on first start |
| `k8s/` | Kustomize manifests for Kubernetes |
| `.github/workflows/ci.yml` | CI: gofmt, `go mod tidy`, vet, tests with PostgreSQL and `-race`, Docker build, manifests, gitleaks |
| `Justfile` | Development recipes |
| `docs/stay-fit.md` | Scope, architecture, API, and data model |
| `docs/development-plan.md` | Known issues and planned steps |
