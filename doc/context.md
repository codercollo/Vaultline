# Vaultline Context — Milestone M3 Complete

## Enforced File Count & Status

- **Active Milestone:** M3 (Audit) — **Complete**
- **M3 Hand-Written Files:** 13 / 13 created
  1. `db/migration/000003_snapshots.up.sql`
  2. `db/migration/000003_snapshots.down.sql`
  3. `db/query/snapshot.sql`
  4. `replay/engine.go`
  5. `replay/verifier.go`
  6. `replay/snapshot.go`
  7. `replay/engine_test.go`
  8. `replay/testdata/golden_events.json`
  9. `worker/distributor.go`
  10. `worker/processor.go`
  11. `worker/scheduler.go`
  12. `worker/tasks.go`
  13. `cmd/vaultctl/main.go`
- **Cumulative Hand-Written Files:** 63 / 71 (M0: 12, M1: 18, M2: 20, M3: 13)
- **Tool-Generated Targets Expected After Running Tooling (`make sqlc`):** `db/sqlc/*` (`CreateSnapshot`, `GetLatestSnapshotBeforeSeq`, `GetLatestSnapshotBeforeTime`, `ListSnapshots`)

## Established Contracts & Types (M0–M3)

- **Replay & Audit (`replay`):**
  - `replay.Engine`: `ReplayUntilSeq`, `ReplayUntilTime`, `ReplayAll` using `core.Apply` from nearest snapshot or event log start.
  - `replay.Verifier`: `Verify` recomputes wallet balances/versions from events, compares against live `wallets` rows, and checks per-currency balance conservation invariants.
  - `replay.SnapshotStore` / `replay.NewFileSnapshotStore`: writes state JSON + SHA-256 checksum and records rows in `snapshots`.
- **Background Jobs (`worker`):**
  - `worker.TaskDistributor` & `worker.RedisTaskDistributor` (`VerifyLedger`, `TakeSnapshot`, `BuildProjections`).
  - `worker.RedisTaskProcessor` & `worker.Scheduler` (`0 0 * * *` snapshot, `0 2 * * *` nightly verify, `0 * * * *` hourly projections).
- **Audit CLI (`cmd/vaultctl`):**
  - `vaultctl replay` (`--until-seq`, `--until-time`, `--compare-left`/`--compare-right`) and `vaultctl verify`.

## Next Milestone: M4 (Production) — Exact Dependencies & Files

- **Package Dependency Rules:**
  - `cmd/vaultline/main.go` wires full Phase 1 runtime (`gRPC` server, `gateway` HTTP handler, `Asynq` processor/scheduler, graceful shutdown via `errgroup`).
  - `Dockerfile`, `docker-compose.yaml`, `.github/workflows/deploy.yml`, `eks/*.yaml`, and `loadtest/transfer.js` complete Phase 1 production delivery.
- **M4 Hand-Written Files Required (8 files -> 71 / 71 cumulative):**
  1. `Dockerfile`
  2. `docker-compose.yaml`
  3. `.github/workflows/deploy.yml`
  4. `eks/deployment.yaml`
  5. `eks/service.yaml`
  6. `eks/ingress.yaml`
  7. `eks/issuer.yaml`
  8. `loadtest/transfer.js`
