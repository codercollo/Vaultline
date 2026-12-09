# Vaultline Context — Milestone M0 Complete

## Enforced File Count & Status

- **Active Milestone:** M0 (Foundation) — **Complete**
- **M0 Hand-Written Files:** 12 / 12 created
  - `go.mod`
  - `.gitignore`
  - `Makefile`
  - `sqlc.yaml`
  - `app.env`
  - `doc/db.dbml`
  - `db/migration/000001_users_sessions.up.sql`
  - `db/migration/000001_users_sessions.down.sql`
  - `db/query/user.sql`
  - `db/query/session.sql`
  - `util/config.go`
  - `cmd/vaultline/main.go`
- **Cumulative Hand-Written Files:** 12 / 71 (M0–M4)
- **Tool-Generated Targets:** `go.sum`, `db/sqlc/*`

## Schema & Runtime Contracts Established in M0

- **Module:** `github.com/codercollo/vaultline` (Go 1.22+)
- **Identity Schema (`000001_users_sessions`):**
  - `users`: `username` (PK), `hashed_password`, `full_name`, `email` (UNIQUE), `role` (`depositor | banker` via `users_role_valid`), `password_changed_at`, `created_at`
  - `sessions`: `id` (UUID PK), `username` (FK -> `users.username`), `refresh_token`, `user_agent`, `client_ip`, `is_blocked`, `expires_at`, `created_at`
- **Config (`util.Config`):** `DBSource`, `MigrationURL`, `GRPCServerAddress`, `HTTPServerAddress`, `RedisAddress`, `LogLevel`, `AccessTokenDuration`, `RefreshTokenDuration`

## Next Milestone: M1 (Core Ledger) — Exact Dependencies & Files

- **Package Dependency Rules:**
  - `core/` must NOT import `db`, `time`, or `math/rand` (enforced via `depguard` in `.golangci.yml`).
  - `db/` depends on `core/` and generated `db/sqlc`.
  - `util/` (`money.go`, `money_test.go`, `random.go`) supports minor-unit conversion and test fixtures.
- **Go Dependencies Needed in M1:**
  - `github.com/shopspring/decimal` (decimal string <-> minor units)
  - `github.com/stretchr/testify` (`require`, `assert`)
- **M1 Hand-Written Files Required (18 files -> 30 / 71 cumulative):**
  1. `.golangci.yml`
  2. `.github/workflows/ci.yml`
  3. `db/migration/000002_ledger.up.sql` (`wallets`, `commands`, `events`, `events_immutable` trigger, `REVOKE UPDATE, DELETE` on `events`)
  4. `db/migration/000002_ledger.down.sql`
  5. `db/query/wallet.sql` (including ascending-id `FOR NO KEY UPDATE` lock)
  6. `db/query/ledger.sql` (`commands` + `events` insert, lookup, and replay range reads)
  7. `core/types.go` (`Command`, `Event`, `State`)
  8. `core/machine.go` (`Decide`, `Apply`)
  9. `core/machine_test.go`
  10. `db/store.go` (`Store`, `SQLStore`, `execTx`)
  11. `db/tx_transfer.go` (`TransferTx`)
  12. `db/tx_credit.go` (`CreditTx`)
  13. `db/main_test.go`
  14. `db/wallet_test.go`
  15. `db/tx_transfer_test.go`
  16. `util/money.go`
  17. `util/money_test.go`
  18. `util/random.go`
