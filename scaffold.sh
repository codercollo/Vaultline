#!/usr/bin/env bash
set -Eeuo pipefail

# Vaultline Phase 1 (M0-M4) scaffold.
# Run from the project root, or set MODULE_PATH before running:
#   MODULE_PATH=github.com/your-org/vaultline bash scaffold.sh
#
# Existing files are preserved. Missing files are created with minimal
# package declarations so every hand-written Go file is immediately valid
# Go syntax. Generated outputs are intentionally not fabricated.

ROOT="${ROOT:-.}"
MODULE_PATH="${MODULE_PATH:-vaultline}"

if ! command -v go >/dev/null 2>&1; then
  echo "Warning: Go was not found on PATH; creating the scaffold anyway." >&2
fi

mkdir -p "$ROOT"
cd "$ROOT"

mkdir -p \
  .github/workflows \
  cmd/vaultline cmd/vaultctl \
  proto pb \
  doc \
  db/migration db/query db/sqlc db/mock \
  core gapi gateway/swagger token val util worker replay/testdata \
  eks loadtest

create_file() {
  local path="$1"
  local content="$2"
  if [[ -e "$path" ]]; then
    printf 'keep   %s\n' "$path"
  else
    mkdir -p "$(dirname "$path")"
    printf '%s\n' "$content" > "$path"
    printf 'create %s\n' "$path"
  fi
}

create_go() {
  local path="$1"
  local pkg="$2"
  create_file "$path" "package ${pkg}"
}

# Root configuration
create_file go.mod "module ${MODULE_PATH}

go 1.23"
create_file .gitignore "# Go
/bin/
/dist/
*.exe
*.test
*.out
coverage.*
vendor/

# Generated code and API assets
/pb/
/db/sqlc/
/db/mock/store.go
/doc/schema.sql
/gateway/swagger/

# Local configuration and secrets
app.env
.env
.env.*
!.env.example

# IDE / OS
.idea/
.vscode/
.DS_Store"
create_file .golangci.yml "version: \"2\"
run:
  timeout: 5m
linters:
  enable:
    - depguard
    - errcheck
    - govet
    - ineffassign
    - staticcheck
    - unused
  settings:
    depguard:
      rules:
        core-no-io:
          files:
            - \"**/core/**/*.go\"
          deny:
            - pkg: \"database/sql\"
              desc: \"core must remain a pure state machine\"
            - pkg: \"time\"
              desc: \"core must remain deterministic\"
            - pkg: \"math/rand\"
              desc: \"core must not use randomness\""
create_file Makefile "# Vaultline development targets
.PHONY: postgres createdb migrateup migratedown sqlc proto mock db_docs server test lint docker

postgres:
\tdocker compose up -d postgres

createdb:
\t@echo \"Create the application database here\"

migrateup:
\t@echo \"Run database migrations up here\"

migratedown:
\t@echo \"Run database migrations down here\"

sqlc:
\tsqlc generate

proto:
\tbuf generate

mock:
\tmockgen -source=db/store.go -destination=db/mock/store.go -package=mock

db_docs:
\t@echo \"Generate database documentation here\"

server:
\tgo run ./cmd/vaultline

test:
\tgo test -race ./...

lint:
\tgolangci-lint run

docker:
\tdocker compose build"
create_file sqlc.yaml "version: \"2\"
sql:
  - engine: \"postgresql\"
    queries: \"db/query/\"
    schema: \"doc/schema.sql\"
    gen:
      go:
        package: \"db\"
        out: \"db/sqlc\"
        sql_package: \"pgx/v5\"
        emit_interface: true"
create_file app.env "# Non-secret local defaults. Supply secrets through environment variables.
ENVIRONMENT=development
HTTP_SERVER_ADDRESS=0.0.0.0:8080
GRPC_SERVER_ADDRESS=0.0.0.0:9090
DB_DRIVER=postgres
DB_SOURCE=postgresql://root:secret@localhost:5432/vaultline?sslmode=disable
REDIS_ADDRESS=localhost:6379
TOKEN_SYMMETRIC_KEY=replace-this-with-a-local-development-key
ACCESS_TOKEN_DURATION=15m
REFRESH_TOKEN_DURATION=24h"

# Container and deployment files
create_file Dockerfile "FROM golang:1.23-alpine AS builder
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/vaultline ./cmd/vaultline

FROM alpine:3.20
WORKDIR /app
COPY --from=builder /out/vaultline /app/vaultline
COPY app.env /app/app.env
EXPOSE 8080 9090
ENTRYPOINT [\"/app/vaultline\"]"
create_file docker-compose.yaml "services:
  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_USER: root
      POSTGRES_PASSWORD: secret
      POSTGRES_DB: vaultline
    ports:
      - \"5432:5432\"
    healthcheck:
      test: [\"CMD-SHELL\", \"pg_isready -U root -d vaultline\"]
      interval: 5s
      timeout: 5s
      retries: 5
  redis:
    image: redis:7-alpine
    ports:
      - \"6379:6379\"
    healthcheck:
      test: [\"CMD\", \"redis-cli\", \"ping\"]
      interval: 5s
      timeout: 3s
      retries: 5
  api:
    build: .
    ports:
      - \"8080:8080\"
      - \"9090:9090\"
    depends_on:
      postgres:
        condition: service_healthy
      redis:
        condition: service_healthy"

create_file .github/workflows/ci.yml "name: ci
on:
  push:
    branches: [main]
  pull_request:
jobs:
  test:
    runs-on: ubuntu-latest
    services:
      postgres:
        image: postgres:16
        env:
          POSTGRES_USER: root
          POSTGRES_PASSWORD: secret
          POSTGRES_DB: vaultline
        ports: [5432:5432]
        options: >-
          --health-cmd \"pg_isready -U root -d vaultline\"
          --health-interval 5s --health-timeout 5s --health-retries 5
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - run: go test -race ./...
      - uses: golangci/golangci-lint-action@v6"
create_file .github/workflows/deploy.yml "name: deploy
on:
  workflow_dispatch:
jobs:
  deploy:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - name: Build, push to ECR, and roll out to EKS
        run: echo \"Configure AWS credentials, ECR push, secrets, and EKS rollout\""

# Go entry points and package files
create_go cmd/vaultline/main.go main
create_go cmd/vaultctl/main.go main

# Database package: handwritten files use package db.
for file in \
  db/store.go db/tx_transfer.go db/tx_credit.go \
  db/main_test.go db/wallet_test.go db/tx_transfer_test.go; do
  create_go "$file" db
done

# Pure deterministic state machine.
for file in core/types.go core/machine.go core/machine_test.go; do
  create_go "$file" core
done

# gRPC handlers.
for file in \
  gapi/server.go gapi/auth.go gapi/error.go gapi/logger.go \
  gapi/rpc_transfer.go gapi/rpc_wallet.go gapi/rpc_user.go \
  gapi/main_test.go gapi/rpc_transfer_test.go gapi/rpc_wallet_test.go \
  gapi/rpc_user_test.go; do
  create_go "$file" gapi
done

create_go gateway/gateway.go gateway

for file in token/maker.go token/paseto_maker.go token/jwt_maker.go token/token_test.go; do
  create_go "$file" token
done

create_go val/validator.go val
for file in util/config.go util/money.go util/money_test.go util/password.go util/random.go; do
  create_go "$file" util
done

for file in worker/distributor.go worker/processor.go worker/scheduler.go worker/tasks.go; do
  create_go "$file" worker
done

for file in replay/engine.go replay/verifier.go replay/snapshot.go replay/engine_test.go; do
  create_go "$file" replay
done

# Protocol, schema, migrations, queries, and load-test placeholders.
create_file proto/wallet.proto 'syntax = "proto3";

package vaultline;
option go_package = "vaultline/pb";

service WalletService {
  // Define wallet and transfer RPCs here.
}'
create_file proto/user.proto 'syntax = "proto3";

package vaultline;
option go_package = "vaultline/pb";

service UserService {
  // Define user and session RPCs here.
}'
create_file doc/db.dbml "// Vaultline database schema source (DBML).
// Define users, sessions, wallets, commands, events, and snapshots here."
create_file db/migration/000001_users_sessions.up.sql "-- TODO: create users and sessions tables."
create_file db/migration/000001_users_sessions.down.sql "-- TODO: drop users and sessions tables."
create_file db/migration/000002_ledger.up.sql "-- TODO: create wallets, commands, events, and immutability trigger."
create_file db/migration/000002_ledger.down.sql "-- TODO: drop ledger tables and trigger."
create_file db/migration/000003_snapshots.up.sql "-- TODO: create snapshots table."
create_file db/migration/000003_snapshots.down.sql "-- TODO: drop snapshots table."
create_file db/query/user.sql "-- TODO: sqlc user queries."
create_file db/query/session.sql "-- TODO: sqlc session queries."
create_file db/query/wallet.sql "-- TODO: sqlc wallet queries; include ordered FOR NO KEY UPDATE lock."
create_file db/query/ledger.sql "-- TODO: sqlc command and event queries."
create_file db/query/snapshot.sql "-- TODO: sqlc snapshot queries."
create_file replay/testdata/golden_events.json '[]'
create_file eks/deployment.yaml "# TODO: Kubernetes Deployment with replicas, probes, and secret-backed env."
create_file eks/service.yaml "# TODO: ClusterIP service for HTTP and gRPC ports."
create_file eks/ingress.yaml "# TODO: NGINX ingress routes and TLS."
create_file eks/issuer.yaml "# TODO: cert-manager ClusterIssuer."
create_file loadtest/transfer.js "// TODO: k6 transfer scenario measuring TPS and p99 by phase."

cat <<EOF

Vaultline Phase 1 scaffold created.
Module path: ${MODULE_PATH}

Next:
  1. Review go.mod and set MODULE_PATH to your repository's real Go module path.
  2. Run: go mod tidy
  3. Fill in the TODOs and generate code with the Makefile targets.

Generated outputs intentionally left for their generators:
  go.sum, pb/*, db/sqlc/*, db/mock/store.go, doc/schema.sql,
  gateway/swagger/*

Note: this creates the Phase 1 (M0-M4) layout only; M5/M6 are not included.
EOF
