# Research: Live Trading Core on Bitkub

Docs read on **2026-12-18** from the official repo https://github.com/bitkub/bitkub-official-api-docs
(pages show no "last updated" date; newest change-log entry in both v3 and v4 is 2026-12-09).
Base URL: `https://api.bitkub.com`. Docs: [rest-v3.md](https://github.com/bitkub/bitkub-official-api-docs/blob/master/rest-v3.md),
[rest-v4.md](https://github.com/bitkub/bitkub-official-api-docs/blob/master/rest-v4.md).
Names `restful-api.md` / `restful-api-v3.md` do not exist (404); the real files are `rest-v3.md` and `rest-v4.md`.

## A. Confirmed Bitkub facts

| ID | Fact | Source |
|----|------|--------|
| B1 | Signed requests send headers `X-BTK-APIKEY`, `X-BTK-TIMESTAMP` (ms, from `GET /api/v3/servertime`), `X-BTK-SIGN` (HMAC-SHA256, hex). Payload: `{timestamp}{METHOD}{/api/path}{?query or body}`. GET example `1699381086593GET/api/v3/market/my-order-history?sym=BTC_THB`; POST example `1699376552354POST/api/v3/market/place-bid{"sym":"thb_btc","amt":1000,"rat":10,"typ":"limit"}`. POST bodies are JSON. | rest-v3.md, Authentication |
| B2 | The HMAC key is not named in the docs; it is presumably the API secret. The first signed call (balances) proves it. | rest-v3.md |
| B3 | Allowed timestamp skew is not stated. Error `V1004-CW` is "Signature has expired" (v4). Use servertime for every signed call. | rest-v4.md |
| B4 | `POST /api/v3/market/place-bid` and `place-ask` body: `sym`, `amt`, `rat` ("use 0 for market order"), `typ` (`limit`/`market`), optional `client_id` (string), optional `post_only`. `amt` has "no trailing zeros". Response echoes `id`, `typ`, `amt`, `rat`, `fee`, `cre`, `rec`, `ts`, `ci` (client id). Request numbers are JSON numbers. | rest-v3.md |
| B5 | `POST /api/v3/market/cancel-order` body: `sym`, `id`, `sd` (`buy`/`sell`). | rest-v3.md |
| B6 | `GET /api/v3/market/my-open-orders?sym=` (sym required) returns `id, side, type, rate, fee, credit, amount, receive, parent_id, super_id, client_id, ts`. Warning: `amount` and `receive` swap meaning between buy and sell. | rest-v3.md |
| B7 | `GET /api/v3/market/order-info?sym=&id=&sd=` (all required). The docs call it `order-info`, not `my-order-info`. Status: `filled`, `unfilled` or `cancelled`. The README says `cancelled` may be removed on 2026-04-09; the current page does not confirm that. | rest-v3.md, README |
| B8 | `GET /api/v3/market/my-order-history?sym=` with `lmt`, `cursor`, `start`, `end`, `pagination_type` (`page`/`keyset`). Page pagination is deprecated since 2025-09-08, so use keyset. | rest-v3.md |
| B9 | v3 `wallet` and `balances` were **removed on 2026-05-26**. Use v4 `GET /api/v4/wallet/balances` (items `currency, available, reserved, total` as strings). | rest-v3.md change log, rest-v4.md |
| B10 | Public market data (v3, no auth): `symbols`, `ticker`, `bids?sym&lmt`, `asks?sym&lmt`, `depth`, `trades`. | rest-v3.md |
| B11 | **No sandbox or test endpoint is documented.** No order timeout or expiry parameter is documented (only `post_only`). | rest-v3.md |
| B12 | **No global minimum order is stated.** The `symbols` example shows `min_quote_size` and `quantity_step`. Error 15 is "Amount too low", with no threshold. | rest-v3.md |
| B13 | **Maker and taker fee rates are not stated in the API docs.** Responses carry a `fee` amount. The rate page is https://www.bitkub.com/fee/cryptocurrency (not fetched). | rest-v3.md, rest-v4.md |
| B14 | **No endpoint returns a key's permissions.** `/api/v4/user/limits` returns daily limits, not permissions. Permission errors are 52 (v3) or `A1001-CW` (v4). | rest-v3.md, rest-v4.md |
| B15 | `client_id` is accepted on place-bid and place-ask and echoed back (`ci`). **No endpoint looks an order up by `client_id`.** `my-open-orders` returns `client_id`, but only for open orders and filtered by `sym`. | rest-v3.md |
| B16 | Rate limits (429 blocks for 30 s): place-bid/ask 150 req/s, cancel 200, open-orders 150, order-history 100, order-info 100, asks/bids 100, servertime 2000 per 10 s; v4 balances 150 req/s. | rest-v3.md, rest-v4.md |
| B17 | v3 errors include 3 invalid key, 5 IP not allowed, 6 bad signature, 8 bad timestamp, 11 invalid symbol, 13/14 bad rate, 15 amount too low, 18 insufficient balance, 21 invalid order for cancel, 55 cancel-only mode, 56/57 suspended buying/selling, 90 server error. v4 errors look like `{"code":"V1007-CW","message":...}`. | rest-v3.md, rest-v4.md |
| B18 | Symbol format is inconsistent in the docs: lowercase `btc_thb` in request tables, uppercase `BTC_THB` in some examples and responses, and one example uses `thb_btc`. Rule: send `btc_thb` (lowercase, coin first), as in the param tables, and verify with a contract test. | rest-v3.md |

## B. Design decisions

- **D1 Language and server**: Go, `net/http` with the Go 1.22+ `ServeMux` (no chi, per constitution XVI). Go 1.27.5 is installed.
- **D2 Money**: `shopspring/decimal` everywhere. Request numbers for `amt`/`rat` are rendered from decimals without trailing zeros (B4).
- **D3 Storage**: SQLite via `modernc.org/sqlite` (pure Go, no cgo on Windows) with `sqlc` for typed queries. sqlc is not installed; generated code is committed. Stores history only, never secrets (XI).
- **D4 Logging**: `log/slog` with a redacting handler. The key and secret types implement `slog.LogValuer` and `String()` returning `[redacted]`.
- **D5 Rate limiting**: `golang.org/x/time/rate`, one limiter per endpoint group, set below the B16 limits.
- **D6 Dry run**: no sandbox (B11), so dry run runs the whole path (preview, risk guard, sizing, payload build, signing) against live public data and **never sends** the place or cancel request. History marks it `dry_run`.
- **D7 Withdrawal permission**: not detectable (B14). The connect form has a required tick "this key has no withdrawal permission" and the connect call refuses without it. The spec FR-002 is amended. Detectable mismatch is still refused: bad signature, IP not allowed (5), permission errors.
- **D8 Minimum order**: read at runtime from `GET /api/v3/market/symbols` (`min_quote_size`, `quantity_step`, `price_step`), cached for 5 minutes; if unavailable, buys are blocked (II). Nothing hard-coded (B12).
- **D9 Fee**: the rate is not in the API docs (B13), so it is a **required config value** `fee_rate`, with no hard-coded default, taken from https://www.bitkub.com/fee/cryptocurrency. The preview labels it an estimate; the real `fee` from the order response and history is what gets recorded. **Action for the user**: confirm the rate before the first live run.
- **D10 Uncertain results**: the order is sent with `client_id` = our UUID (B4). After a timeout or network error, never resend. Look in `my-open-orders?sym=` and match `client_id` (B6, B15). If not open, check `my-order-history` (keyset, since the submit time) for a matching order, comparing `client_id` if the history returns it, else side, amount and rate within the time window. If still unknown, the attempt is `unknown`: buys stay blocked (II) until reconciliation resolves it or the user marks it resolved.
- **D11 Timeout cancel**: no server-side timeout (B11), so a client-side timer cancels an unfilled limit order after `order_ttl` (default 60 s, configurable, **hypothesis H2**). After the cancel call, the status is checked with `order-info`. Partial fills stay as partial fills. Restart loses the timer; reconciliation lists open orders for manual cancel.
- **D12 Prices**: preview uses `asks?sym&lmt=1` for buys and `bids?sym&lmt=1` for sells (B10), fetched fresh for each preview and again just before placing (the user's answer 3). Limit orders only (**H2**).
- **D13 Balances**: v4 `wallet/balances` (B9). Available balance, not total, is what the risk guard uses.
- **D14 UI**: Next.js static export, copied into `backend/internal/webui/dist` by `scripts/build-ui.ps1` (go:embed cannot read outside the module) and embedded in the Go binary, served on the same origin at `127.0.0.1` (no CORS). In dev, `next dev` proxies `/api` to the Go server.
- **D15 Rate and clock**: sign with `X-BTK-TIMESTAMP` from `servertime` (B1, B3).
- **D16 Liquidity**: from `GET /api/v3/market/ticker?sym=` only (no depth): spread `(lowest_ask - highest_bid) / lowest_ask <= max_spread_pct` and 24h quote volume `>= min_quote_volume_thb` (**H7**).
- **D17 Localhost guard**: Host allow-list, Origin match on POST/DELETE, per-process random token injected into `index.html`. Binding to 127.0.0.1 alone does not stop other web pages or DNS rebinding from reaching the API.
- **D18 Coin set**: open-orders and reconciliation queries (which need `sym`) cover coins with non-terminal local attempts and coins with a non-zero balance. Orders on other coins are visible only through balances.
- **D19 Resolving unknown attempts**: `POST /api/attempts/{id}/resolve` after a Thai confirmation; it sets `abandoned` and releases the budget; if Bitkub later shows the order, reconciliation records `appeared_after_abandon` and Bitkub wins.

## C. Hypotheses to test with the first live runs

- **H1**: Market data is fresh if fetched within 10 seconds (`freshness_limit`, configurable). Refetched at preview and just before placing.
- **H2**: Limit-only orders with a 60 s client-side cancel (`order_ttl`, configurable). No market orders in the MVP.
- **H3**: The HMAC key is the API secret (B2).
- **H4**: `my-order-history` returns `client_id`; if it does not, the fallback match in D10 applies.
- **H5**: Lowercase `btc_thb` is accepted by all endpoints (B18).
- **H6**: The order status values in B7 are still current.
- **H7**: Liquidity thresholds `max_spread_pct` 1.0 and `min_quote_volume_thb` 1,000,000 are reasonable; tune after first live runs.
- **H9**: `preview_ttl` of 30 s is a reasonable preview lifetime.
- **H8** (confirmed 2026-12-19 from a recorded public fixture): the v3 ticker is a bare JSON array (no `error`/`result` envelope) whose item has string fields `highest_bid`, `lowest_ask` and `quote_volume` (24h THB); `symbol` comes back uppercase (`BTC_THB`) although lowercase `btc_thb` was sent (H5 holds for the ticker, asks and bids).
- **H10** (investigated 2026-12-19; meaning of `quantity_step` NOT confirmed, sizing no longer depends on it):
  - **Docs say nothing.** `symbols` documents no field meanings ("Field Descriptions: N/A") in [rest-v3.md](https://github.com/bitkub/bitkub-official-api-docs/blob/master/rest-v3.md) and in the official Developer Center ([api.bitkub.com/docs](https://api.bitkub.com/docs)); both show only the BTC_THB example with `quantity_step "1"`, `quantity_scale 0`, `price_step "0.01"`, `price_scale 2`, `base_asset_scale 8`, `quote_asset_scale 2`, `min_quote_size 10`. A web search found no definition either. place-bid's `amt` is "Amount to spend" (THB) and place-ask's is the coin quantity.
  - **Recorded data** (public `GET /api/v3/market/symbols`, 476 rows, 466 THB pairs, 2026-12-19): `quantity_step` = 10^-`quantity_scale` and `price_step` = 10^-`price_scale` in all 466; `base_quantity_scale` = `base_asset_scale` and `quote_quantity_scale` = `quote_asset_scale` in all 466; `quantity_scale` differs from the coin scale for 217 pairs (BTC: 0 vs 8). `quantity_step` is "1" for pairs priced from 0.0013 to 1,547,340 THB, so it is not a coin-order grid (one BTC is about 1.5M THB against a 10 THB minimum).
  - **Decision:** do not use `quantity_step`. `sizing` rounds the THB amount to `quote_asset_scale` decimals, the coin quantity to `base_asset_scale` decimals and the price to `price_step`. The scales are an unconfirmed hypothesis; being wrong makes Bitkub refuse an order (error 15 or similar), not place a wrong one. The smallest live order (T069, the user's) is what settles it: record what Bitkub accepts here.
  - Also: asks/bids `timestamp` is the resting order's time, so freshness uses our own fetch time.

## D. Deliberately not done

Market orders, websockets, v4 crypto/fiat endpoints, any AI, rules or scanning (feature 002).
