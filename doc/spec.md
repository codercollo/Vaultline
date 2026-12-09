# Vaultline — Wallet Service Specification

> **Status:** Draft v1 · **Language:** Go 1.22+ · **Primary store:** PostgreSQL

Vaultline is a backend wallet service that moves money between wallets with strict correctness, full auditability, and a clear path to horizontal scale.

---

## 1. Goal and Scope

### 1.1 Requirements

| # | Requirement | Target |
|---|---|---|
| R1 | Balance transfer between two wallets | `POST /v1/wallet/balance_transfer` |
| R2 | Throughput | **1,000,000 TPS** (design target; see §9 for the phased plan) |
| R3 | Availability | **≥ 99.99%** (~52.6 min downtime/year) |
| R4 | Transactional guarantees | A transfer is atomic: both legs apply or neither does |
| R5 | Reproducibility | Any historical balance can be rebuilt by replaying events from the beginning |

### 1.2 Out of scope
- Foreign exchange. A transfer requires the currency to match both wallets.
- Card/bank top-ups, payouts, fees, and any feature other than transfers.

### 1.3 Supporting scope
A transfer cannot be tested or observed without a few extras, kept minimal:
- Create wallet, read balance, read transfer status.
- A **banker-only** credit endpoint to seed funds (dev/test and operations). See §14.

---

## 2. Design Decisions

### 2.1 Approaches considered

| Approach | Outcome |
|---|---|
| In-memory sharded key-value store (Redis) | **Rejected.** A transfer touches two nodes with no atomicity and no durability. Redis is used only for queues and caching. |
| Sharded relational DBs + two-phase commit (2PC) | **Rejected.** Locks are held across network round trips and the coordinator is a single point of failure. |
| Try-Confirm/Cancel (TC/C) | **Alternative.** Application-level, database-agnostic, allows parallel steps; needs a phase-status table and out-of-order handling. Built only if latency across many steps is measured as a bottleneck. |
| Saga (linear, orchestrated) | **Chosen** for cross-shard transfers, run as a **Temporal workflow** (§7.2). |
| Hand-built saga coordinator with a phase-status table | **Rejected.** Temporal already provides durable state, retries, timers, and visibility; building them is the largest avoidable cost for a one-developer team. |
| Event sourcing + CQRS | **Chosen** as the core model (§4). |
| File-based log and state, snapshots, Raft replication, push channel | **Phase 3** (§9). Postgres replication covers Phases 1–2. |

### 2.2 Invariants
1. **Debit first, then credit.** Crediting first can strand money if another actor spends it before a rollback.
2. **Amounts are never floats.** The API carries `amount` as a string; storage uses integer minor units.
3. **Commands are intentions, events are facts.** Commands may be rejected and may involve I/O. Events are validated, immutable, past-tense, and applied deterministically.
4. **State is derived.** Balances are a view of the event log, never the source of truth.
5. **Only events need the strongest durability.** State and snapshots can always be regenerated from them.
6. **Idempotency by `transaction_id`.** A retried command never applies twice.
7. **Intermediate imbalance is legal inside a distributed transaction** (after the debit, the sum is temporarily short), but it must be visible, bounded, and always resolved to completion or rollback.

---

## 3. Stack

| Concern | Choice |
|---|---|
| Language | Go 1.22+ |
| Database | PostgreSQL |
| Schema design / docs | DBML + dbdocs, generated `doc/schema.sql` |
| Migrations | `golang-migrate`, versioned `up/down`, also run on startup |
| Data access | **sqlc v2** (type-safe codegen) over **pgx/v5** (`pgxpool`) |
| API | **gRPC + gRPC-Gateway** (one implementation serves gRPC and REST) |
| API docs | OpenAPI/Swagger generated from protobuf, embedded in the binary |
| Validation | Dedicated `val` package with structured field violations |
| Config | **Viper** (`app.env` + environment override, twelve-factor) |
| Auth | **PASETO v2.local** (default) or JWT v5 behind a `token.Maker` interface; refresh-token sessions |
| Authorization | RBAC (`depositor`, `banker`) + ownership checks |
| Async work | **Redis + Asynq** (`TaskDistributor` / `TaskProcessor`) |
| Saga orchestration (Phase 2) | **Temporal** ([Go SDK](https://docs.temporal.io/develop/go), `go.temporal.io/sdk`): one workflow per cross-shard transfer, activities for the shard-local debit, credit, and compensation |
| Logging | **zerolog** with gRPC interceptor and HTTP middleware |
| Testing | `testify`, `gomock` (`mockgen`), table-driven tests |
| Containers | Multi-stage Docker image, docker-compose |
| CI/CD | GitHub Actions: test with Postgres service container, build, push to ECR, deploy to EKS |
| Cloud | AWS: RDS, ECR, Secrets Manager, EKS, Route53, ElastiCache; NGINX Ingress + cert-manager |
| Build automation | `Makefile` (`postgres`, `migrateup`, `sqlc`, `proto`, `mock`, `server`, `test`, `db_docs`) |
| Shutdown | `errgroup` graceful shutdown of gRPC, HTTP gateway, and Asynq worker |

### 3.1 Additions for scale and audit
| Need | Addition | Phase |
|---|---|---|
| Event-log replication and leader election | `hashicorp/raft` (or `etcd-io/raft`) | 3 |
| Local append-only log + local state | mmap-backed file log + RocksDB (`grocksdb`) or SQLite | 3 |
| Command ordering across services | Kafka (optional, only if Raft/file log is not adopted) | 2 |
| Snapshot storage | S3-compatible object storage | 2–3 |
| Shard map / config | etcd or ZooKeeper | 2 |
| Durable saga orchestration | Temporal Server (Temporal Cloud, or self-hosted on EKS with Postgres persistence) + Go SDK worker | 2 |
| Decimal parsing at the API edge | `shopspring/decimal` (string → minor units) | 1 |

---

## 4. Domain Model (Event Sourcing + CQRS)

### 4.1 Vocabulary

| Term | Meaning |
|---|---|
| **Command** | `BalanceTransfer{transaction_id, from, to, amount, currency}`. May be rejected. Stored in FIFO order. |
| **Event** | Validated fact: `Debited{wallet, amount}` and `Credited{wallet, amount}`. Past tense, immutable, ordered. |
| **State** | Wallet balances (`wallet_id → balance`), materialized in Postgres. |
| **State machine** | (1) `Decide(command, state) → events` (validation; may read state). (2) `Apply(state, event) → state` (**pure and deterministic**: no I/O, no randomness, no clock reads). |
| **Read model** | Projections built from events by read-only state machines (balances, hourly views, audit views). Eventually consistent. |

### 4.2 Rules
- `Apply` takes timestamps from the event, never from `time.Now()`.
- One command yields **zero or more** events. Rejection yields zero events and a recorded reason.
- Event order follows command order per partition.
- Writes go to events **first**; state is a cache of what events say.

---

## 5. API

Defined in `.proto` with `google.api.http` annotations; REST is served by gRPC-Gateway.

### 5.1 Core endpoint

```
POST /v1/wallet/balance_transfer
```

| Field | Type | Notes |
|---|---|---|
| `from_account` | string | debit wallet |
| `to_account` | string | credit wallet |
| `amount` | **string** | decimal, e.g. `"12.50"`; parsed to minor units; never float |
| `currency` | string | ISO 4217; must match both wallets |
| `transaction_id` | uuid | client-generated deduplication key |

Response:
```json
{ "status": "success", "transaction_id": "01589980-2664-11ec-9621-0242ac130002" }
```

`status` ∈ `success | pending | failed`. A repeat call with the same `transaction_id` returns the **original** result with no new effect.

### 5.2 Supporting endpoints

| Method | Path | Purpose | Role |
|---|---|---|---|
| POST | `/v1/wallets` | create wallet for owner + currency | depositor |
| GET | `/v1/wallets/{id}` | read balance (read model) | owner / banker |
| GET | `/v1/transfers/{transaction_id}` | transfer status (pull model) | owner / banker |
| POST | `/v1/admin/credit` | seed funds (writes a `Credited` event) | banker |
| POST | `/v1/users`, `/v1/users/login`, `/v1/tokens/renew_access` | identity and sessions | public |

### 5.3 Status model: pull now, push later
- **Phase 1–2:** synchronous result on the happy path; `GET /v1/transfers/{id}` otherwise (in Phase 2, backed by `phase_status`).
- **Phase 3:** the read path pushes completion to the gateway, exposed as a gRPC server-stream `WatchTransfer`.

### 5.4 Error mapping
Inspect `pgconn.PgError` codes and map to gRPC/HTTP codes:

| Condition | gRPC | HTTP |
|---|---|---|
| Invalid field / currency mismatch / amount ≤ 0 | `InvalidArgument` + field violations | 400 |
| Insufficient funds | `FailedPrecondition` | 422 |
| Unknown wallet | `NotFound` | 404 |
| Not owner of `from_account` | `PermissionDenied` | 403 |
| Same `transaction_id`, different payload | `AlreadyExists` | 409 |
| Same `transaction_id`, same payload | return original result | 200 |
| Serialization failure / deadlock after retries | `Aborted` | 409/503 |

---

## 6. Data Model (PostgreSQL)

Authored in DBML (`doc/db.dbml`), compiled to `doc/schema.sql`, applied by `golang-migrate`. All money is `BIGINT` minor units.

```sql
CREATE TABLE users (
  username            VARCHAR PRIMARY KEY,
  hashed_password     VARCHAR NOT NULL,
  full_name           VARCHAR NOT NULL,
  email               VARCHAR UNIQUE NOT NULL,
  role                VARCHAR NOT NULL DEFAULT 'depositor',
  password_changed_at TIMESTAMPTZ NOT NULL DEFAULT '0001-01-01Z',
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
  id            UUID PRIMARY KEY,
  username      VARCHAR NOT NULL REFERENCES users(username),
  refresh_token VARCHAR NOT NULL,
  user_agent    VARCHAR NOT NULL,
  client_ip     VARCHAR NOT NULL,
  is_blocked    BOOLEAN NOT NULL DEFAULT FALSE,
  expires_at    TIMESTAMPTZ NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE wallets (
  id          BIGSERIAL PRIMARY KEY,
  owner       VARCHAR NOT NULL REFERENCES users(username),
  currency    CHAR(3) NOT NULL,                 -- ISO 4217
  balance     BIGINT  NOT NULL CHECK (balance >= 0),
  version     BIGINT  NOT NULL DEFAULT 0,       -- last applied event seq
  status      VARCHAR NOT NULL DEFAULT 'active',
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (owner, currency)
);

CREATE TABLE commands (
  transaction_id UUID PRIMARY KEY,              -- idempotency key
  type           VARCHAR NOT NULL,              -- 'balance_transfer' | 'credit'
  payload        JSONB   NOT NULL,
  payload_hash   BYTEA   NOT NULL,              -- detects same id with different payload
  status         VARCHAR NOT NULL,              -- received | applied | rejected
  reject_reason  VARCHAR,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE events (
  seq            BIGSERIAL PRIMARY KEY,         -- global order within a partition
  transaction_id UUID   NOT NULL REFERENCES commands(transaction_id),
  wallet_id      BIGINT NOT NULL REFERENCES wallets(id),
  type           VARCHAR NOT NULL,              -- 'debited' | 'credited'
  amount         BIGINT NOT NULL CHECK (amount > 0),
  balance_after  BIGINT NOT NULL,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON events (wallet_id, seq);
CREATE INDEX ON events (transaction_id);

-- Events are append-only.
CREATE FUNCTION forbid_mutation() RETURNS trigger AS $$
BEGIN RAISE EXCEPTION 'events are immutable'; END; $$ LANGUAGE plpgsql;
CREATE TRIGGER events_immutable BEFORE UPDATE OR DELETE ON events
  FOR EACH ROW EXECUTE FUNCTION forbid_mutation();

CREATE TABLE snapshots (                        -- Phase 2+
  id          BIGSERIAL PRIMARY KEY,
  as_of_seq   BIGINT NOT NULL,
  as_of_time  TIMESTAMPTZ NOT NULL,
  location    VARCHAR NOT NULL,                 -- object-storage URI
  checksum    BYTEA NOT NULL
);

CREATE TABLE phase_status (                     -- Phase 2+: lives on the DEBIT shard only
  transaction_id      UUID PRIMARY KEY,         -- the distributed transaction
  content             JSONB NOT NULL,           -- from, to, amount, currency
  debit_status        VARCHAR NOT NULL DEFAULT 'not_sent',  -- not_sent | succeeded | failed
  credit_status       VARCHAR NOT NULL DEFAULT 'not_sent',  -- not_sent | succeeded | failed
  second_phase        VARCHAR,                  -- NULL | cancel (compensation) | confirm (TC/C only)
  second_phase_status VARCHAR,                  -- NULL | succeeded | failed
  out_of_order        BOOLEAN NOT NULL DEFAULT FALSE,
  updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

---

## 7. Transfer Algorithm

### 7.1 Phase 1: single shard, one ACID transaction

Implemented through a generic `execTx` wrapper (rollback on error).

```
execTx(ctx, func(q *Queries) error {
  1. INSERT INTO commands (...) ON CONFLICT (transaction_id) DO NOTHING
        → on conflict: compare payload_hash
             same  → load and return original result
             diff  → return AlreadyExists
  2. Lock wallets in ASCENDING id order:
        SELECT ... FROM wallets WHERE id IN (a,b) ORDER BY id FOR NO KEY UPDATE
  3. Decide (validation):
        wallets exist and are active, same currency, amount > 0,
        balance(from) >= amount, caller owns `from`
        → on failure: UPDATE commands SET status='rejected'; commit; return error
  4. Append events (debit first, then credit):
        INSERT events (debited,  from, amount, balance_after)
        INSERT events (credited, to,   amount, balance_after)
  5. Apply: UPDATE wallets SET balance=..., version=... (both rows)
  6. UPDATE commands SET status='applied'
})
```

**Why this is safe**
- *Deadlock avoidance:* locking in ascending-id order removes the circular wait in bidirectional transfers (A→B vs B→A). `FOR NO KEY UPDATE` avoids unnecessary foreign-key lock contention.
- *No negative balance:* validated under row lock, with `CHECK (balance >= 0)` as a backstop.
- *Idempotency:* the primary key on `transaction_id` closes the retry race.
- *Isolation:* `READ COMMITTED` is sufficient because correctness comes from explicit row locks. Use `REPEATABLE READ` only for the replay/verification job's consistent reads.

### 7.2 Phase 2: cross-shard Saga on Temporal

When `from` and `to` live on different shards, the transfer runs as a **Temporal workflow** (`TransferWorkflow`), one workflow per transfer, with `WorkflowID = transaction_id`. Temporal is the coordinator: it drives the steps, retries, and timers. The **phase status table** (§6) records the transaction's progress in SQL and holds the out-of-order flag.

```
 Client ─► gapi ─► StartWorkflow(ID = transaction_id) ─► TransferWorkflow
                                    │
                                    ├─(0) InitPhaseStatus   on Shard(from)  create the phase_status row
                                    ├─(1) DebitLeg          on Shard(from)  checks out_of_order flag
                                    │        fails ─► return failed (nothing to undo)
                                    ├─(2) CreditLeg         on Shard(to)    (retried with backoff)
                                    │        succeeds ─► RecordCredit on Shard(from) ─► return success
                                    └─(3) credit fails permanently
                                             ─► CompensateDebit on Shard(from)   second_phase = cancel
                                             ─► return failed
```

**Phase status table**
- One row per distributed transaction, stored in the database that holds the **debit** wallet (the account the money leaves). It holds the transaction's content, the status of each leg, the second phase (`cancel` = compensation) and its status, and the **out-of-order flag**.
- Leg statuses are `not_sent | succeeded | failed`. The in-flight state ("sent, no response yet") is tracked by Temporal.
- `DebitLeg` updates `debit_status` inside the same local transaction that applies the debit, so the status and the money can never disagree. `RecordCredit` and `CompensateDebit` update the rest on the debit shard.
- The row gives `GET /v1/transfers/{id}` a SQL source for status and gives auditors a queryable record. It overlaps with Temporal's history by design; it can be trimmed later if Temporal's visibility proves enough.

**Compensation is the second phase of the same transaction, not a new command.**
- The debit shard has exactly one `commands` row for the transaction (the debit). The compensating `credited` event is appended under the **same** `transaction_id`; `events` already allows many events per transaction.
- Compensation is made idempotent by `phase_status.second_phase_status`: `CompensateDebit` locks the row, returns success if the second phase already succeeded, and otherwise appends the event and sets the status in one local transaction.
- The credit shard needs no extra bookkeeping: it has one `commands` row for the credit leg, and a credit is never compensated.

**Out-of-order protection (flag in the phase status table)**
- If `CompensateDebit` reaches the debit shard and finds no debit command for the transaction, it moves no money. It upserts the `phase_status` row with `out_of_order = true` and the second phase set to `cancel`, then returns success.
- `DebitLeg` always checks the flag inside its local transaction. If the flag is set, it records the command as `rejected` (reason `cancelled`) and returns failure without moving money.

Rules:
- Debit is **always** step 1; credit is step 2; compensation, if needed, is step 3. Compensation runs in a disconnected context so it still executes if the workflow is cancelled.
- `WorkflowID = transaction_id` with the reject-duplicate ID policy gives idempotency at the orchestration level. A retried request attaches to the existing workflow and returns its result.
- Temporal activities are **at-least-once**. Every activity is one local ACID transaction on one shard and is idempotent by `transaction_id` through the `commands` row and the phase status row. Business errors (insufficient funds, unknown wallet) are non-retryable; infrastructure errors retry with backoff.
- Workflow code must be deterministic: no `time.Now()`, no `rand`, no direct DB or network access. All I/O is inside activities. This is the same discipline as `core/`.
- The temporary shortfall between step 1 and step 2 is expected. Temporal's retries and timeouts drive a stuck transfer to completion or rollback, and open workflows are visible in the Temporal UI and through visibility queries (§13).
- Same-shard transfers never touch Temporal or the phase status table; they use §7.1.
- TC/C remains the documented alternative if parallel Try steps are ever needed (it would use the same table with `confirm`). Not built unless measured.

### 7.3 Phase 3: replicated, file-based event sourcing
Per partition, a Raft group of 3 or 5 nodes. The leader validates commands, appends events to a local mmap-backed log, and Raft replicates them. Every node applies events to RocksDB state. Read-only state machines feed the push channel. Only the **event log** is replicated for durability; commands, state, and snapshots are derivable. A client retrying after a leader crash is safe because of `transaction_id`.

---

## 8. Architecture

```
                 ┌────────────────────────────────────────────────┐
 REST/JSON ───►  │  gRPC-Gateway (HTTP, Swagger, CORS, logger)     │
 gRPC      ───►  │  gRPC server (auth interceptor, zerolog, val)   │
                 └───────────────┬────────────────────────────────┘
                                 │ db.Store / token.Maker / worker.TaskDistributor
                 ┌───────────────▼───────────────┐      ┌───────────────────┐
                 │   Wallet core (Decide/Apply)  │─────►│  Asynq (Redis)    │
                 │   TransferTx · execTx         │      │  projections,     │
                 └───────────────┬───────────────┘      │  verifier,        │
                                 │                      │  snapshotter      │
                 ┌───────────────▼───────────────┐      └─────────┬─────────┘
                 │ PostgreSQL (sqlc + pgxpool)   │◄───────────────┘
                 │ wallets · commands · events   │
                 └───────────────────────────────┘
        Phase 2 adds: shard router (etcd) + Temporal (server, workflow, worker)
        Phase 3 adds: Raft group per partition, RocksDB state, push channel
```

### 8.1 Repository layout

```
vaultline/
├── gapi/           # gRPC handlers: transfer, wallet, user, auth
├── core/           # Decide/Apply pure state machine (no I/O imports)
├── db/
│   ├── migration/  # *.up.sql / *.down.sql
│   ├── query/      # sqlc-annotated SQL
│   ├── sqlc/       # generated
│   ├── mock/       # generated by mockgen (db.Store)
│   └── store.go    # Store interface + SQLStore + execTx + TransferTx
├── saga/           # Temporal workflow, activities, worker, shard router   (Phase 2)
├── replay/         # replay engine, verifier, snapshotter
├── worker/         # TaskDistributor / TaskProcessor (Asynq)
├── token/          # Maker (PASETO, JWT v5)
├── val/            # validators
├── util/           # config (Viper), random, money (decimal <-> minor units)
├── proto/ pb/      # protobuf + generated stubs
├── doc/            # db.dbml, schema.sql, swagger
├── eks/            # Kubernetes manifests
├── .github/workflows/{ci.yml,deploy.yml}
├── Dockerfile  docker-compose.yaml  Makefile  sqlc.yaml  app.env
└── main.go
```

`core/` must not import the database layer, `time`, or `math/rand`. A `depguard` lint rule enforces this so determinism is a compile-time property, not a convention.

---

## 9. Scale Plan and Capacity

### 9.1 Capacity math
A transfer is two operations, so **1M transfers/s = 2M operations/s**.

| Per-node TPS | Nodes needed |
|---|---|
| 100 | 20,000 |
| 1,000 | 2,000 |
| 10,000 | 200 |

Raising per-node TPS is the main cost lever, which motivates local, sequential, append-only I/O in Phase 3.

### 9.2 Phase plan

| Phase | Architecture | Realistic ceiling | Goal |
|---|---|---|---|
| **1** | Single Postgres primary + 1–2 replicas, `TransferTx`, events table | low thousands TPS | Correctness, reproducibility, full delivery pipeline, deploy to EKS |
| **2** | N Postgres shards by `hash(wallet_id) % N`, Temporal-orchestrated Saga, snapshots | `N × ~1–3k` | Horizontal scale, cross-shard correctness |
| **3** | Raft groups + file-based log + RocksDB per partition, push channel | 10k+ per node; 1M TPS with ~100–200 partitions | Hit the 1M TPS target |

**Note:** 1M TPS is a design target. Phases 1–2 do not reach it; correctness is shipped and proven first, and Phase 3 starts only when load tests justify it. Temporal runs one workflow per cross-shard transfer and persists several history events for each, so it is sized for cross-shard transfers only and its throughput is bounded by the Temporal cluster. Revisit the coordinator choice in Phase 3 based on load tests. Every phase keeps the same API and event schema, so migration is a storage change, not a contract change.

### 9.3 Sharding rules
- Shard key: `wallet_id` (hash). The shard map lives in etcd; changes are versioned.
- A cross-shard transfer's workflow is identified by `transaction_id`; the `phase_status` row lives on the **debit** shard.
- Hot wallets (e.g., merchants) are a known risk (§13).

---

## 10. Reproducibility, Audit, and Reconciliation

| Auditor question | Mechanism |
|---|---|
| What was the balance at a given time? | `replay --until <ts\|seq>`: replay events (from the nearest snapshot) up to that point |
| Are historical and current balances correct? | `verify`: recompute each wallet from events and compare to `wallets.balance`; check the sum-of-balances invariant per currency |
| Is the logic still correct after a code change? | `replay --compare <old-binary> <new-binary>`: same event log, both versions, outputs must be identical |

**Jobs (Asynq periodic tasks):**
- **Verifier:** nightly full replay vs live state. Any mismatch raises a P1 alert.
- **Snapshotter:** daily at **00:00**, writes an immutable snapshot to object storage with a checksum and records it in `snapshots`.
- **Stuck-transfer monitor** (Phase 2): Temporal retries and timeouts resolve transfers; an alert fires on any transfer workflow open past its SLA.
- **Projection builders (CQRS):** hourly views for double-charge investigation and balance reads.

Read models lag the write path but always catch up (eventual consistency).

---

## 11. Security

- **Auth:** PASETO v2.local access tokens (short TTL) + refresh-token sessions with revocation.
- **Authorization:** RBAC. A `depositor` can only transfer **from** wallets they own; a `banker` can credit and audit.
- **Secrets:** AWS Secrets Manager (DB URL, token key); never in the image or repo.
- **Transport:** TLS via NGINX Ingress + cert-manager; gRPC and HTTP both behind Ingress.
- **Input:** strict validation; `amount` must match the currency's exponent (`^[0-9]+(\.[0-9]{1,N})?$`); reject floats and scientific notation.
- **Events table:** write-only for the app role; `UPDATE`/`DELETE` revoked and blocked by trigger.
- **Logs:** never log full tokens or secrets.

---

## 12. Testing Strategy

| Layer | Tests |
|---|---|
| `core` (Decide/Apply) | Table-driven tests; **property tests**: sum of balances conserved, no negative balances, replay of any event prefix is deterministic |
| `db` | `TestMain` DB and random-data helpers; `TransferTx` with concurrent goroutines; **bidirectional** transfers (no deadlock); **duplicate `transaction_id`** under concurrency (exactly one effect); insufficient funds; rollback leaves no events |
| `gapi` | `gomock` for `db.Store`, `worker.TaskDistributor`, `token.Maker`; custom matchers where hashes/UUIDs are non-deterministic; authenticated, unauthenticated, and expired-token cases |
| `saga` | Workflow logic with Temporal's test suite (`go.temporal.io/sdk/testsuite`): debit fails, credit fails with compensation, activity retries, duplicate start. DB tests for **compensate-before-debit** (out-of-order flag) and for repeated `CompensateDebit` (idempotent). Fault injection: worker crash mid-workflow |
| `replay` | Golden event log → known balances; old vs new code equivalence |
| Load | k6 or `ghz` against a staging stack; publish TPS and p99 per phase |
| CI | `ci.yml`: Postgres service container → migrate → `go test -race ./...`; coverage gate on `core`, `gapi`, `db` |

---

## 13. Non-Functional Targets and Risks

| Area | Target / Decision |
|---|---|
| Availability | 99.99%. Phase 1: Postgres HA (Patroni or RDS Multi-AZ), ≥ 2 stateless service replicas, graceful shutdown with readiness probes, zero-downtime rolling deploys |
| Durability | RPO = 0 for events (synchronous replication of the event commit); RTO < 60 s |
| Latency | p99 transfer < 100 ms in Phase 1 single-shard; budget confirmed after first load test |
| Observability | zerolog JSON logs, request IDs, Prometheus metrics (TPS, open transfer workflows, workflow failures, replay lag, lock wait), alerts on verifier mismatches |
| Cost | Regular audit of idle EKS, NAT, ELB, RDS, and ElastiCache resources |

**Key risks**
1. **Hot wallets** serialize on row locks. Mitigation: per-wallet sub-accounts or batched event application in Phase 3.
2. **Saga partial states** visible to readers. Mitigation: status API exposes `pending`; workflow SLA alert.
3. **Raft complexity.** Mitigation: use a maintained library, never hand-roll, and defer until needed.
4. **Clock/ordering assumptions.** Mitigation: order by `seq`, not wall-clock.
5. **Temporal operations.** A new stateful system to run (server plus persistence). Mitigation: use Temporal Cloud or a minimal self-hosted cluster, and use it only for cross-shard transfers.

---

## 14. Open Questions

1. Is the banker-credit endpoint acceptable for seeding funds, or should funding come from an external system?
2. Currency exponent handling (JPY 0, USD 2, BHD 3): a `currencies` table or a fixed list?
3. Is Raft (Phase 3) a hard requirement, or is Postgres synchronous replication acceptable as the HA story?
4. Is a browser client planned? (Decides whether CORS and a web frontend are in scope.)
5. Retention policy for events and snapshots (financial audit retention period).
6. Temporal hosting: Temporal Cloud, or self-hosted on EKS with Postgres persistence?

---

## 15. Delivery Plan

| Milestone | Deliverables |
|---|---|
| **M0 Foundation** | Repo, Makefile, Docker Postgres, DBML schema, migrations, sqlc v2 + pgx |
| **M1 Core ledger** | `wallets` / `commands` / `events`, `TransferTx` with idempotency and ordered locking, concurrency tests, CI |
| **M2 API + auth** | Proto, gRPC + gateway, validation, error mapping, PASETO, sessions, RBAC, embedded Swagger, mocks, full handler coverage |
| **M3 Audit** | Replay engine, verifier, snapshotter, Asynq jobs, CQRS projections, transfer-status endpoint |
| **M4 Production** | Dockerfile, compose, ECR/RDS/EKS, Secrets Manager, Ingress + TLS, graceful shutdown, metrics, load test |
| **M5 Scale-out** | Shard router, Temporal server + worker, `TransferWorkflow` and activities, `phase_status` table with out-of-order flag, workflow tests and fault injection |
| **M6 Throughput** | Raft groups, file-based log + RocksDB, push channel; load test toward the 1M TPS target |

**Definition of done for every milestone:** CI green (`go test -race`), migrations reversible, Swagger regenerated, no `core/` purity violations, verifier reports zero mismatches on the test dataset.
