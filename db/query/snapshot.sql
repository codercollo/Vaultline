-- name: CreateSnapshot :one
INSERT INTO snapshots (
  as_of_seq,
  as_of_time,
  location,
  checksum
) VALUES (
  $1, $2, $3, $4
) RETURNING *;

-- name: GetLatestSnapshotBeforeSeq :one
SELECT * FROM snapshots
WHERE as_of_seq <= $1
ORDER BY as_of_seq DESC
LIMIT 1;

-- name: GetLatestSnapshotBeforeTime :one
SELECT * FROM snapshots
WHERE as_of_time <= $1
ORDER BY as_of_time DESC, as_of_seq DESC
LIMIT 1;

-- name: ListSnapshots :many
SELECT * FROM snapshots
ORDER BY as_of_seq DESC
LIMIT $1
OFFSET $2;