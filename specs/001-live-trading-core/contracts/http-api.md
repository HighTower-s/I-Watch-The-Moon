# Local HTTP API (UI <-> Go server)

Bound to `127.0.0.1` only; same origin as the UI; no CORS. JSON in and out. Every request must have Host
`127.0.0.1:<port>` or `localhost:<port>`. Every POST and DELETE must carry a matching `Origin` and the header
`X-Moon-Token` (random per process, injected into the served `index.html` as `<meta name="moon-token">`;
never returned by any API). Failures return `403 bad_host`, `403 bad_origin` or `403 bad_token`. Error body:
`{"code":"<english_code>","message_th":"<Thai text>"}`. No response ever contains the key or secret.
Money fields are strings.

| Method | Path | Purpose | Request | Success response |
|--------|------|---------|---------|------------------|
| POST | /api/connect | Verify key, start session | `api_key`, `api_secret`, `no_withdraw_confirmed` (must be true), `budget_thb`, `per_order_max_thb`, `max_orders`, `dry_run` | `{connected:true, balances:[...]}` |
| POST | /api/disconnect | Drop the key from memory | none | `{connected:false}` |
| GET | /api/state | Session status | none | `{connected, kill_switch, dry_run, budget_thb, spent_thb, orders_placed, max_orders, reconciled_at}` |
| GET | /api/balances | Fresh balances | none | `{balances:[{currency,available,reserved,total}]}` |
| GET | /api/symbols | THB coins for the forms | none | `{symbols:[{coin,min_quote_size,tradable}]}` |
| POST | /api/preview | Preview a buy or sell | `coin`, `side`, `amount_thb` (buy) or `amount_coin` / `all:true` (sell) | `{preview_id, price, est_coin, est_fee_thb, price_fetched_at, risk:[...]}` |
| POST | /api/orders | Confirm a preview and place it | `preview_id` | `{attempt_id, status, bitkub_order_id?}` |
| GET | /api/orders/open | Open orders from Bitkub for coins with non-terminal local attempts or non-zero balance | none | `{orders:[{id,coin,side,price,amount,filled}]}` |
| POST | /api/orders/{id}/cancel | Cancel an order | none | `{status}` |
| POST | /api/kill-switch | Turn on or off | `{on:bool}` | `{kill_switch}` |
| POST | /api/attempts/{id}/resolve | Abandon an `unknown` attempt | `confirmed:true` (UI shows the Thai text "ฉันตรวจสอบในแอป Bitkub แล้ว และไม่พบคำสั่งนี้") | `{status:"abandoned"}` |
| GET | /api/history | Attempts with risk results | query `limit`, `before` | `{attempts:[...]}` |
| GET | /api/mismatches | Reconciliation mismatches | none | `{mismatches:[...]}` |

Rules:
- A `preview_id` expires after `preview_ttl` (default 30 s); `POST /api/orders` re-fetches the price and re-runs the
  risk guard. A buy is rejected with `price_moved` if the new best ask is above the previewed price; a sell if the new best bid is below it. A repeated confirm of the same `preview_id` returns the first result.
- Every endpoint except `/api/connect`, `/api/state` and `/api/disconnect` returns `401 not_connected` before a key is verified. `/api/disconnect` returns 200 `{connected:false}` when already disconnected.
- Two codes name the kill switch: `kill_switch` is the risk-guard check recorded in `risk_results`; `kill_switch_on` is the API error returned by `/api/preview` and `/api/orders`.
- In dry run, `POST /api/orders` and `/api/orders/{id}/cancel` never call Bitkub.
- Error statuses: `400` for refused input and Bitkub refusals (`bad_request`, `invalid_session`, `no_withdraw_unconfirmed`, `bitkub_<code>`), `401 not_connected`, `403` from the guard, `409 already_connected` (connect while a session exists; disconnect first), `429 rate_limited` (Bitkub blocked the client for 30 s), `502 verify_failed` (Bitkub could not be reached or answered unreadably). Every error body is `{code, message_th}`.
- `POST /api/orders` answers `{attempt_id, status, bitkub_order_id?, code?, message_th?}`: `200` for `open`, `filled`, `simulated` and `unknown` (the Thai text says the result is unknown), `403` with `code` = the guard check (`budget`, `price_moved`, ...) for `rejected`, `400` with `code` = `bitkub_<n>` for `failed`. An unknown or expired `preview_id` is `400 preview_expired`. `GET /api/symbols` lists tradable and non-tradable pairs; the UI offers only tradable ones.
- Cancel and kill-switch endpoints work while the kill switch is on; `/api/orders` and `/api/preview`
  return `kill_switch_on`.
