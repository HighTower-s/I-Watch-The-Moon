-- Money and quantities are decimals stored as TEXT; times are UTC fixed-width RFC 3339 text
-- (so text order is time order). No table holds a key or secret (Principle XI).
-- Applied by adapters/sqlite on open; every statement is idempotent.

CREATE TABLE IF NOT EXISTS attempts (
    id              TEXT PRIMARY KEY,
    created_at      TEXT NOT NULL,
    coin            TEXT NOT NULL,
    side            TEXT NOT NULL CHECK (side IN ('buy', 'sell')),
    amount_thb      TEXT NOT NULL,
    amount_coin     TEXT NOT NULL,
    price           TEXT NOT NULL,
    dry_run         INTEGER NOT NULL CHECK (dry_run IN (0, 1)),
    bitkub_order_id TEXT,
    status          TEXT NOT NULL CHECK (status IN ('rejected', 'submitting', 'open', 'partially_filled',
                                                    'filled', 'cancelled', 'failed', 'unknown', 'abandoned', 'simulated')),
    reject_reason   TEXT,
    updated_at      TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS attempts_created_at ON attempts (created_at);
CREATE INDEX IF NOT EXISTS attempts_coin_side_status ON attempts (coin, side, status);

CREATE TABLE IF NOT EXISTS risk_results (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    attempt_id TEXT NOT NULL REFERENCES attempts (id),
    "check"    TEXT NOT NULL CHECK ("check" IN ('kill_switch', 'budget', 'per_order_max', 'max_orders', 'min_order',
                                                'balance', 'duplicate_inflight', 'fresh_data', 'tradable',
                                                'liquidity', 'reconciled', 'data_error')),
    passed     INTEGER NOT NULL CHECK (passed IN (0, 1)),
    detail     TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS risk_results_attempt ON risk_results (attempt_id);

CREATE TABLE IF NOT EXISTS fills (
    id         TEXT PRIMARY KEY,
    attempt_id TEXT NOT NULL REFERENCES attempts (id),
    quantity   TEXT NOT NULL,
    price      TEXT NOT NULL,
    fee_thb    TEXT NOT NULL,
    filled_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS fills_attempt ON fills (attempt_id);

CREATE TABLE IF NOT EXISTS mismatches (
    id           TEXT PRIMARY KEY,
    detected_at  TEXT NOT NULL,
    attempt_id   TEXT REFERENCES attempts (id),
    kind         TEXT NOT NULL CHECK (kind IN ('status_differs', 'unknown_on_bitkub', 'missing_on_bitkub',
                                               'appeared_after_abandon')),
    local_value  TEXT NOT NULL,
    bitkub_value TEXT NOT NULL,
    resolution   TEXT NOT NULL
);
