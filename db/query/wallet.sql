-- name: CreateWallet :one
INSERT INTO wallets (
  owner,
  currency,
  balance,
  version,
  status
) VALUES (
  $1, $2, $3, $4, $5
) RETURNING *;

-- name: GetWallet :one
SELECT * FROM wallets
WHERE id = $1 LIMIT 1;

-- name: GetWalletByOwnerCurrency :one
SELECT * FROM wallets
WHERE owner = $1 AND currency = $2 LIMIT 1;

-- name: ListWallets :many
SELECT * FROM wallets
WHERE owner = $1
ORDER BY id
LIMIT $2
OFFSET $3;

-- name: GetWalletsForUpdateOrdered :many
SELECT * FROM wallets
WHERE id = ANY($1::bigint[])
ORDER BY id ASC
FOR NO KEY UPDATE;

-- name: UpdateWalletState :one
UPDATE wallets
SET
  balance = $2,
  version = $3
WHERE id = $1
RETURNING *;