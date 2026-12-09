-- name: CreateCommandIfNotExists :one
INSERT INTO commands (
  transaction_id,
  type,
  payload,
  payload_hash,
  status,
  reject_reason
) VALUES (
  $1, $2, $3, $4, $5, $6
)
ON CONFLICT (transaction_id) DO NOTHING
RETURNING *;

-- name: GetCommand :one
SELECT * FROM commands
WHERE transaction_id = $1 LIMIT 1;

-- name: UpdateCommandOutcome :one
UPDATE commands
SET
  status = $2,
  reject_reason = $3
WHERE transaction_id = $1
RETURNING *;

-- name: AppendEvent :one
INSERT INTO events (
  transaction_id,
  wallet_id,
  type,
  amount,
  balance_after
) VALUES (
  $1, $2, $3, $4, $5
) RETURNING *;

-- name: GetEvent :one
SELECT * FROM events
WHERE seq = $1 LIMIT 1;

-- name: ListEventsByTransaction :many
SELECT * FROM events
WHERE transaction_id = $1
ORDER BY seq ASC;

-- name: ListEventsRange :many
SELECT * FROM events
WHERE seq > $1 AND seq <= $2
ORDER BY seq ASC;

-- name: ListEventsAfterSeq :many
SELECT * FROM events
WHERE seq > $1
ORDER BY seq ASC;