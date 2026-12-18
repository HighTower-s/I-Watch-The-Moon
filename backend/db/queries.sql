-- name: InsertAttempt :exec
INSERT INTO attempts (id, created_at, coin, side, amount_thb, amount_coin, price, dry_run,
                      bitkub_order_id, status, reject_reason, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateAttempt :execrows
UPDATE attempts
SET status = sqlc.arg(status),
    bitkub_order_id = COALESCE(sqlc.narg(bitkub_order_id), bitkub_order_id),
    reject_reason = COALESCE(sqlc.narg(reject_reason), reject_reason),
    updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: InsertRiskResult :exec
INSERT INTO risk_results (attempt_id, "check", passed, detail, created_at) VALUES (?, ?, ?, ?, ?);

-- name: InsertFill :exec
INSERT INTO fills (id, attempt_id, quantity, price, fee_thb, filled_at) VALUES (?, ?, ?, ?, ?, ?);

-- name: InsertMismatch :exec
INSERT INTO mismatches (id, detected_at, attempt_id, kind, local_value, bitkub_value, resolution)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: ListAttempts :many
SELECT * FROM attempts WHERE created_at < sqlc.arg(before) ORDER BY created_at DESC, id DESC LIMIT sqlc.arg(max_rows);

-- name: ListNonTerminalAttempts :many
SELECT * FROM attempts WHERE status IN ('submitting', 'open', 'partially_filled', 'unknown') ORDER BY created_at;

-- name: CountInFlight :one
SELECT COUNT(*) FROM attempts
WHERE coin = ? AND side = ? AND dry_run = 0 AND status IN ('submitting', 'open', 'partially_filled', 'unknown');

-- name: ListFillsByAttempt :many
SELECT * FROM fills WHERE attempt_id = ? ORDER BY filled_at, id;

-- name: ListRiskResultsByAttempt :many
SELECT * FROM risk_results WHERE attempt_id = ? ORDER BY id;

-- name: ListMismatches :many
SELECT * FROM mismatches ORDER BY detected_at DESC, id DESC LIMIT sqlc.arg(max_rows);
