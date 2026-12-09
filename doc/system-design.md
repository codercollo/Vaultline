# Vaultline — System Design

Flow charts for the wallet service. Diagrams are Mermaid and render on GitHub, GitLab, and most Markdown viewers. Phase 1 is what gets built first; Phase 2 and 3 are the scale-out path (see `spec.md`).

---

## 1. Design evolution

How the design arrives at event sourcing, and what each earlier option was rejected for.

```mermaid
flowchart TD
  S1["In-memory sharded KV<br/>Redis + ZooKeeper"]
  S2["Relational shards + 2PC"]
  S3["Saga on Temporal (or TC/C)<br/>application-level distributed transaction"]
  S4["Event sourcing + CQRS<br/>CHOSEN core model"]
  S5["File-based log + snapshots + Raft + push<br/>Phase 3 throughput path"]

  S1 -->|"no atomic cross-node update, not durable"| S2
  S2 -->|"locks held across network, coordinator is a SPOF"| S3
  S3 -->|"state is hard to audit or reproduce"| S4
  S4 -->|"1M TPS needs local sequential I/O and replication"| S5

  style S4 fill:#d4edda,stroke:#2e7d32,color:#111
  style S5 fill:#e3f2fd,stroke:#1565c0,color:#111
```

---

## 2. System architecture (Phase 1)

```mermaid
flowchart LR
  C["Client"] -->|"HTTPS / gRPC"| I["NGINX Ingress<br/>TLS"]
  I --> GW["gRPC-Gateway<br/>REST to gRPC"]
  I --> GS["gRPC server"]
  GW --> GS

  subgraph SVC["Vaultline service"]
    GS --> AUTH["Auth interceptor<br/>PASETO + RBAC"]
    AUTH --> CORE["Wallet core<br/>Decide / Apply"]
    CORE --> TX["TransferTx / CreditTx<br/>execTx wrapper"]
  end

  TX --> PG[("PostgreSQL<br/>wallets, commands, events")]
  GS -->|"enqueue"| RD[("Redis")]
  RD --> WK["Asynq worker"]

  subgraph JOBS["Background jobs"]
    WK --> PROJ["Projection builder"]
    WK --> VER["Verifier<br/>nightly"]
    WK --> SNAP["Snapshotter<br/>00:00 daily"]
  end

  PROJ --> PG
  VER --> PG
  SNAP --> PG
  SNAP --> OBJ[("Object storage<br/>snapshots")]
```

---

## 3. Transfer flow (Phase 1, single shard)

One ACID transaction. Wallets are locked in ascending id order, which prevents deadlocks between A→B and B→A transfers. Debit is always written before credit.

```mermaid
flowchart TD
  A["POST /v1/wallet/balance_transfer"] --> B{"Token valid?"}
  B -- no --> E1["Unauthenticated"]
  B -- yes --> C{"Fields valid?<br/>amount string, currency, UUID"}
  C -- no --> E2["InvalidArgument"]
  C -- yes --> D["BEGIN transaction"]
  D --> F["INSERT command<br/>ON CONFLICT DO NOTHING"]
  F --> G{"transaction_id<br/>already exists?"}
  G -- yes --> H{"Same payload hash?"}
  H -- yes --> R1["Return original result<br/>no new effect"]
  H -- no --> E3["AlreadyExists"]
  G -- no --> I["Lock both wallets<br/>ascending id, FOR NO KEY UPDATE"]
  I --> J{"Wallets exist and active?<br/>Same currency?<br/>Caller owns from-wallet?<br/>Balance >= amount?"}
  J -- no --> K["Mark command rejected<br/>COMMIT"]
  K --> E4["NotFound / PermissionDenied /<br/>FailedPrecondition"]
  J -- yes --> L["Append Debited event<br/>from-wallet"]
  L --> M["Append Credited event<br/>to-wallet"]
  M --> N["Update both balances and versions"]
  N --> O["Mark command applied<br/>COMMIT"]
  O --> P["Enqueue projection task<br/>with small delay"]
  P --> Q["Return success + transaction_id"]

  D -.->|"any error"| X["ROLLBACK<br/>retry on deadlock / serialization failure"]

  style Q fill:#d4edda,stroke:#2e7d32,color:#111
  style R1 fill:#d4edda,stroke:#2e7d32,color:#111
  style X fill:#fdecea,stroke:#c62828,color:#111
```

---

## 4. Command → Event → State (event sourcing + CQRS)

Commands are intentions and may be rejected. Events are validated facts. State and read models are derived from events.

```mermaid
flowchart LR
  CMD["Command<br/>FIFO"] --> DEC["Decide<br/>validate, may read state"]
  DEC -->|"rejected"| REJ["No events<br/>reason recorded"]
  DEC -->|"valid"| EVT["Events<br/>immutable, ordered"]
  EVT --> APP["Apply<br/>pure and deterministic"]
  APP --> ST["State<br/>wallet balances"]
  ST -.->|"read during validation"| DEC

  EVT --> RM1["Read model<br/>balance view"]
  EVT --> RM2["Read model<br/>transfer status"]
  EVT --> RM3["Read model<br/>hourly audit view"]

  style EVT fill:#fff8e1,stroke:#f9a825,color:#111
```

---

## 5. Cross-shard Saga on Temporal (Phase 2)

Used when the two wallets live on different shards. The transfer is a Temporal workflow (`TransferWorkflow`, ID = `transaction_id`). Debit runs first on its shard, credit second. Temporal persists every step, so a worker restart resumes the workflow where it stopped. Same-shard transfers skip Temporal entirely.

```mermaid
flowchart LR
  GS["gapi<br/>BalanceTransfer"] --> RT{"Same shard?"}
  RT -- yes --> TX["TransferTx<br/>single ACID transaction"]
  RT -- no --> TC["Temporal client<br/>start workflow, ID = transaction_id"]
  TC --> TS[("Temporal Server<br/>persistence: Postgres")]
  TS --> TW["Temporal worker<br/>TransferWorkflow + activities"]
  TW --> SA[("Shard A")]
  TW --> SB[("Shard B")]
  TX --> SA
```

```mermaid
sequenceDiagram
  autonumber
  participant C as Client
  participant G as gapi
  participant W as TransferWorkflow (Temporal)
  participant A as Shard A (debit)
  participant B as Shard B (credit)

  C->>G: balance_transfer(transaction_id)
  G->>W: start workflow (ID = transaction_id)
  W->>A: InitPhaseStatus (create phase_status row)
  W->>A: DebitLeg (checks out_of_order flag)
  alt debit fails (business error)
    A-->>W: failed (non-retryable)
    W-->>G: failed (nothing to undo)
  else debit succeeds
    A-->>W: succeeded (debit_status updated in the same transaction)
    W->>B: CreditLeg (retried with backoff)
    alt credit succeeds
      B-->>W: succeeded
      W->>A: RecordCredit (credit_status = succeeded)
      W-->>G: success
    else credit fails permanently
      B-->>W: failed
      W->>A: CompensateDebit (second_phase = cancel)
      A-->>W: succeeded
      W-->>G: failed
    end
  end
  G-->>C: status
  Note over W: Temporal drives and retries; phase_status records progress in SQL
```

### Out-of-order protection

Activities are at-least-once, so a compensation can land on the debit shard before a delayed debit. The compensation leaves an out-of-order flag in the `phase_status` row, and the debit always checks that flag before it moves money. Compensation is the second phase of the same transaction, so it reuses the same `transaction_id` and adds no second command row.

```mermaid
flowchart TD
  X1["CompensateDebit arrives<br/>for transaction_id"] --> X0{"Second phase already<br/>succeeded?"}
  X0 -- yes --> X00["Return success<br/>no-op, idempotent"]
  X0 -- no --> X2{"Debit command exists<br/>on this shard?"}
  X2 -- yes --> X3["Append compensating credited event<br/>second_phase = cancel, status = succeeded"]
  X2 -- no --> X4["Set out_of_order = true<br/>on phase_status, no balance change"]
  X5["Late DebitLeg arrives"] --> X6{"out_of_order flag<br/>set?"}
  X6 -- yes --> X7["Reject command<br/>no money moves"]
  X6 -- no --> X8["Execute debit normally"]
  X4 -.-> X6
```

---

## 6. Audit and replay

The three questions an auditor asks, and how each is answered from the event log.

```mermaid
flowchart TD
  Q["Auditor question"] --> T{"Which?"}

  T -->|"Balance at time T?"| R1["Load nearest snapshot<br/>before T"]
  R1 --> R2["Replay events up to T<br/>via core.Apply"]
  R2 --> R3["Report balance"]

  T -->|"Are balances correct?"| V1["Replay all events<br/>per wallet"]
  V1 --> V2{"Equals wallets.balance<br/>and per-currency sum invariant holds?"}
  V2 -- yes --> V3["OK"]
  V2 -- no --> V4["P1 alert"]

  T -->|"Is new code correct?"| C1["Run old binary<br/>on the event log"]
  T --> C2["Run new binary<br/>on the same log"]
  C1 --> C3{"Outputs identical?"}
  C2 --> C3
  C3 -- yes --> C4["Safe to ship"]
  C3 -- no --> C5["Block release"]

  style V4 fill:#fdecea,stroke:#c62828,color:#111
  style C5 fill:#fdecea,stroke:#c62828,color:#111
```

### Scheduled jobs

```mermaid
flowchart LR
  SCH["Asynq scheduler"] -->|"00:00 daily"| SN["Snapshotter<br/>write snapshot + checksum"]
  SCH -->|"nightly"| VF["Verifier<br/>full replay vs live state"]
  SCH -->|"hourly"| PB["Projection builders"]

  SN --> OS[("Object storage")]
  SN --> SP[("snapshots table")]
  VF -->|"mismatch"| AL["P1 alert"]
```

---

## 7. Replicated event sourcing (Phase 3)

Each partition is a Raft group. Only the event log is replicated for durability; state and snapshots can be rebuilt from it. A client that retries after a leader crash is safe because of `transaction_id`.

```mermaid
flowchart LR
  CL["Client"] --> GW["Gateway<br/>reverse proxy"]
  GW --> LD

  subgraph PART["Partition: Raft group (3 or 5 nodes)"]
    LD["Leader<br/>validate command, append event"]
    F1["Follower 1"]
    F2["Follower 2"]
    LD -->|"replicate event log"| F1
    LD -->|"replicate event log"| F2
  end

  LD --> LOG["mmap event log"]
  LD --> RDB["RocksDB<br/>local state"]
  LD --> RO["Read-only state machine"]
  RO -->|"push result to client"| GW
```

---

## 8. Capacity at a glance

```mermaid
flowchart LR
  P1["Phase 1<br/>1 Postgres primary + replicas<br/>low thousands TPS"] --> P2["Phase 2<br/>N Postgres shards + Temporal Saga<br/>N x 1-3k TPS"]
  P2 --> P3["Phase 3<br/>Raft groups + file log + RocksDB<br/>10k+ per node, ~100-200 partitions for 1M TPS"]

  style P1 fill:#d4edda,stroke:#2e7d32,color:#111
```

A transfer is two operations, so 1M transfers per second means 2M operations per second. Every phase keeps the same API and event schema, so moving up a phase is a storage change, not a contract change.
