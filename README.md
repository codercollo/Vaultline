# Vaultline

A wallet service in Go that moves money between wallets with strict correctness, full auditability, and a clear path to horizontal scale.

> **Status:** design complete, implementation starting. Commands below describe the intended workflow.

## Why it's different

Balances are not the source of truth. Every transfer appends **immutable events**, and balances are derived from them.

- **Atomic:** debit first, credit second, in one ACID transaction. Wallets lock in ID order, so A→B and B→A transfers cannot deadlock.
- **Idempotent:** a client-generated `transaction_id` means a retry never moves money twice.
- **Auditable:** replay the event log to get any balance at any point in time, or verify that new code produces identical results.
- **Scalable:** single Postgres first, then sharded Postgres with a Temporal-orchestrated Saga, then Raft-replicated logs for the 1M TPS target.

## Stack

Go 1.22+ · PostgreSQL · sqlc + pgx/v5 · golang-migrate · gRPC + gRPC-Gateway · PASETO · Redis + Asynq · Viper · zerolog · Docker · GitHub Actions · AWS EKS · Temporal (Phase 2)

## API

```
POST /v1/wallet/balance_transfer
```

| Field | Notes |
|---|---|
| `from_account`, `to_account` | wallet ids |
| `amount` | **string** decimal, e.g. `"12.50"` (never a float) |
| `currency` | ISO 4217, must match both wallets |
| `transaction_id` | client-generated UUID, the idempotency key |

Also: `POST /v1/wallets`, `GET /v1/wallets/{id}`, `GET /v1/transfers/{transaction_id}`, `POST /v1/admin/credit` (banker only), and user/login/token-renew endpoints. gRPC and REST are served from one implementation; Swagger is embedded in the binary.

## Quick start

Requires Go, Docker, `make`, `sqlc`, `golang-migrate`, and `protoc`.

```bash
make postgres      # start PostgreSQL in Docker
make createdb      # create the database
make migrateup     # apply migrations
make server        # run gRPC + HTTP gateway
make test          # unit + concurrency tests
```

Other targets: `make sqlc`, `make proto`, `make mock`, `make db_docs`.
Configuration lives in `app.env`; any value can be overridden by an environment variable. Secrets come from the environment or AWS Secrets Manager, never the repo.

## Phases

| Phase | Architecture | Goal |
|---|---|---|
| 1 | One Postgres primary + replicas, `TransferTx`, events table | Correctness, audit, deployment |
| 2 | Sharded Postgres + Temporal Saga + phase status table | Horizontal scale |
| 3 | Raft groups + file-based log + RocksDB | 1M TPS design target |

Phases 1 and 2 do not reach 1M TPS. Correctness is proven first, then scale.

## Documentation

| File | Contents |
|---|---|
| [`spec.md`](spec.md) | Requirements, domain model, API, algorithms, testing, delivery plan |
| [`project-structure.txt`](project-structure.txt) | Lean file and folder layout, tagged by milestone |
| [`doc/db.dbml`](doc/db.dbml) | Database schema (source of truth) |
| [`doc/system-design.md`](doc/system-design.md) | Architecture and flow charts |

## Testing

Table-driven and property tests on the pure `core/` state machine, concurrent `TransferTx` tests (bidirectional transfers, duplicate `transaction_id`, insufficient funds), `gomock`-based handler tests, and replay tests against a golden event log. CI runs `go test -race ./...` against a Postgres service container.
