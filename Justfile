default:
    @just --list

# Build and start the API and PostgreSQL
up:
    docker compose up -d --build

down:
    docker compose down

# Stop and delete the database volume
reset:
    docker compose down -v

logs:
    docker compose logs -f api

# Start PostgreSQL and wait until it accepts connections
db:
    docker compose up -d db
    until docker compose exec db pg_isready -U postgres -q; do sleep 1; done

# Run the API locally against the Docker database
run port="8080": db
    go run . -port {{port}}

build:
    go build -o stay-fit .

# Unit tests; database tests are skipped without PostgreSQL
test-unit:
    go test ./...

# All tests, including the database tests
test: db
    go test -count=1 ./...

lint:
    go vet ./...
    test -z "$(gofmt -l .)"
    go mod tidy -diff

psql:
    docker compose exec db psql -U postgres

# Create k8s/db.env with a random password, unless it exists
k8s-secrets:
    #!/usr/bin/env sh
    set -eu
    [ -f k8s/db.env ] && exit 0
    pw=$(openssl rand -hex 24)
    umask 077
    printf '%s\n' "POSTGRES_USER=postgres" "POSTGRES_PASSWORD=$pw" "POSTGRES_DB=stay_fit" \
      "DATABASE_URL=host=postgres user=postgres password=$pw dbname=stay_fit sslmode=disable" > k8s/db.env
    echo "wrote k8s/db.env"

# Build the image and import it into this node's containerd
k8s-image:
    docker build -t stay-fit-api:dev .
    docker save stay-fit-api:dev | ctr -n k8s.io images import -

k8s-apply: k8s-secrets
    kubectl apply -k k8s
    kubectl -n stay-fit rollout status statefulset/postgres --timeout=180s
    kubectl -n stay-fit rollout status deployment/stay-fit-api --timeout=180s

k8s-status:
    kubectl -n stay-fit get pods,svc,pvc

k8s-logs:
    kubectl -n stay-fit logs -f deployment/stay-fit-api

k8s-forward port="8080":
    kubectl -n stay-fit port-forward svc/stay-fit-api {{port}}:80

# Delete everything, including the database volume
k8s-delete:
    kubectl delete -k k8s
