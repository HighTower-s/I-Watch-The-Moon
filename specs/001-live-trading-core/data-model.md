# Data Model: Live Trading Core

All money and quantities are decimals stored as TEXT. Times are UTC, stored as RFC 3339 text.
No table holds a key or secret (Principle XI).

## Session (memory only)

- `budget_thb` (decimal, > 0), `per_order_max_thb` (decimal, > 0), `max_orders` (int, >= 1)
- `spent_thb` (decimal, >= 0): derived from attempts and their fills (`Store.Fills`), counting only attempts created since `connected_at`. Canonical rule: for a buy, spent = filled value + fee on filled value (`fee_rate` x filled value) + (unfilled remainder + estimated fee) while the attempt is `submitting`, `open`, `partially_filled` or `unknown`; on cancel only the filled part remains; `abandoned`, `rejected`, `failed` and all dry-run attempts count zero.
- Access: the `Session` port's `Spent()` calls `risk.Spent` over attempts loaded from the Store.
- `orders_placed` (int): derived from attempts like `spent_thb` (`risk.OrdersPlaced`), also only since `connected_at`. Counts attempts that were or may have been sent to Bitkub: `submitting`, `open`, `partially_filled`, `filled`, `cancelled`, `unknown`. Guard rejections (`rejected`), `failed`, `abandoned` and dry runs are excluded.
- `page_token` (random per process, memory only, served to same-origin page loads)
- `kill_switch` (bool), `dry_run` (bool), `connected_at`
- `reconciled_at` (time; zero value = never reconciled since connect). Set by each successful reconciliation run; reset to zero on any reconciliation error (buys are blocked immediately until the next success), on connect and on disconnect. A buy is blocked (check `reconciled`) when it is zero or older than `Config.reconcile_max_age`.
- Credentials: `api_key`, `api_secret` (never persisted, never logged, never returned)

## OrderAttempt (table `attempts`)

- `id` (client order ID, UUID text, primary key)
- `created_at`, `coin` (e.g. `BTC`), `side` (`buy`|`sell`)
- `amount_thb` (buys) or `amount_coin` (sells), `price` (decimal), `dry_run` (bool)
- `bitkub_order_id` (nullable), `status`: `rejected` | `submitting` | `open` |
  `partially_filled` | `filled` | `cancelled` | `failed` | `unknown` | `abandoned` | `simulated`
  (`simulated` is a dry run that passed the guard; nothing was sent to Bitkub)
- Previews are not stored; an attempt exists only once the user confirms.
- `reject_reason` (nullable, English code) with the Thai text rendered at display time
- `updated_at`

State transitions: `submitting -> open -> partially_filled -> filled | cancelled`;
`submitting -> failed` (Bitkub rejected); `submitting -> unknown` (uncertain result) then
`open | filled | cancelled | failed` after recovery; a guard failure goes straight to `rejected`.
`unknown` blocks new buys until resolved. `unknown -> abandoned` only by the user's Thai confirmation
(releases the budget reservation); if the order later appears on Bitkub, reconciliation sets the status
from Bitkub and records a mismatch.

## RiskResult (table `risk_results`)

- `attempt_id` -> attempts.id, `check` (one of `kill_switch`, `budget`, `per_order_max`, `max_orders`,
  `min_order`, `balance`, `duplicate_inflight`, `fresh_data`, `tradable`, `liquidity`, `reconciled`,
  `data_error`), `passed` (bool),
  `detail` (text, English), `created_at`

## Fill (table `fills`)

- `id`, `attempt_id`, `quantity` (decimal > 0), `price` (decimal > 0), `fee_thb` (decimal >= 0), `filled_at`

## Balance (memory, refreshed)

- `currency`, `available`, `reserved`, `total` (decimals as reported by Bitkub), `fetched_at`

## Symbol (memory cache, 5 min)

- `sym`, `min_quote_size`, `quantity_step` (recorded, not used for sizing: research H10), `price_step`, `base_scale` (`base_asset_scale`, coin decimals, hypothesis H10), `quote_scale` (`quote_asset_scale`, THB decimals, hypothesis H10), `tradable` (bool), `fetched_at`

## Ticker (memory, per request)

- `sym`, `highest_bid`, `lowest_ask`, `quote_volume` (24h, THB), `fetched_at`. Field names are a hypothesis
  until confirmed with a recorded public fixture (research H8).

## Preview (memory only, never stored)

- `preview_id`, the request, price, `fetched_at`. Expires after `Config.preview_ttl` (default 30 s, hypothesis H9).
  Repeated confirms of the same `preview_id` return the first result.

## Mismatch (table `mismatches`)

- `id`, `detected_at`, `attempt_id` (nullable), `kind`: `status_differs` | `unknown_on_bitkub` |
  `missing_on_bitkub` | `appeared_after_abandon`, `local_value`, `bitkub_value`, `resolution` (text, e.g. `local set to cancelled`)

## Config (file or flags, not secrets)

- `fee_rate` (required, decimal), `freshness_limit` (default 10s), `order_ttl` (default 60s), `preview_ttl` (default 30s, hypothesis),
  `max_spread_pct` (default 1.0, hypothesis), `min_quote_volume_thb` (default 1000000, hypothesis),
  `reconcile_interval` (default 5m), `reconcile_max_age` (default 2 x `reconcile_interval`, hypothesis), `listen` (fixed `127.0.0.1:<port>`; other hosts rejected at startup)
