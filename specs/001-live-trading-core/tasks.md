# Tasks: Live Trading Core on Bitkub

**Input**: `specs/001-live-trading-core/` (plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md)

**Tests**: REQUIRED for money paths (constitution X): write each test first, see it fail, then implement.

**Format**: `- [ ] T### [P] [US#] Description with file path`. `[P]` = different files, no dependency on unfinished tasks.

**Paths**: Go in `backend/`, UI in `web/`. Field constraints are defined in [data-model.md](./data-model.md); tasks cite them as `data-model.md Entity.field` instead of repeating them.

## Phase 1: Setup

- [X] T001 Create Go module and folders from plan.md Project Structure in `backend/` (`go mod init`, dirs under `internal/`, `cmd/moon/`)
- [X] T002 [P] Add dependencies `shopspring/decimal`, `golang.org/x/time/rate`, `modernc.org/sqlite` in `backend/go.mod`
- [X] T003 [P] Create Next.js app with `output: 'export'`, a `<meta name="moon-token" content="__MOON_TOKEN__">` in the layout, and a dev proxy `/api` to the Go port in `web/next.config.js` and `web/app/layout.tsx`
- [X] T004 [P] Add `backend/db/sqlc.yaml` and install sqlc (`go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest`); commit generated code
- [X] T005 [P] Write the config loader and its tests first: required `fee_rate`; defaults for `freshness_limit`, `order_ttl`, `preview_ttl`, `max_spread_pct`, `min_quote_volume_thb`, `reconcile_interval`; `listen` host must be 127.0.0.1 or startup is refused. Cite `data-model.md Config.fee_rate`, `Config.freshness_limit`, `Config.order_ttl`, `Config.preview_ttl`, `Config.max_spread_pct`, `Config.min_quote_volume_thb`, `Config.reconcile_interval`, `Config.reconcile_max_age`, `Config.listen`. Files: `backend/internal/config/config.go`, `config_test.go`
- [X] T006 [P] Add `backend/scripts/build-ui.ps1` (runs `npm ci` and `npm run build` in `web/`, then copies `web/out` into `backend/internal/webui/dist`) and `backend/internal/webui/webui.go` with `//go:embed all:dist` plus a `dist/.gitkeep`, so the module builds before the first UI build

## Phase 2: Foundational (blocks all stories)

- [X] T007 [P] Write `TestCoreImports` that fails if `internal/core/...` imports `net/http`, `modernc.org/sqlite` or `internal/adapters/...` in `backend/internal/archtest/imports_test.go`
- [X] T008 [P] Define domain types and errors (Order, Attempt, RiskResult, Fill, Balance, Symbol, Ticker, Mismatch, `ErrUncertain`) with decimal fields in `backend/internal/domain/domain.go`, per `data-model.md OrderAttempt.status`, `OrderAttempt.side`, `RiskResult.check`, `Fill.quantity`, `Fill.price`, `Symbol.min_quote_size`, `Mismatch.kind`
- [X] T009 [P] Define the ports `Exchange` (including `Ticker`), `Store`, `Clock` and the read-only `Session` per `contracts/ports.md` in `backend/internal/domain/ports.go`
- [X] T010 [P] Add the Thai message table (risk reasons including liquidity and spread, Bitkub error codes 3, 5, 6, 8, 11, 13, 14, 15, 18, 21, 52, 55, 56, 57, 90, uncertain result, refusals, 403 host/origin/token, the abandon confirmation text from `contracts/http-api.md`) in `backend/internal/thai/messages.go` with a test that every code has Thai text
- [X] T011 [P] Add a redacting `slog` handler and a `Secret` type whose `String`, `GoString`, `LogValue` and `MarshalJSON` return `[redacted]`, with tests in `backend/internal/secret/secret.go` and `secret_test.go`
- [X] T012 SQLite schema and migrations for `attempts`, `risk_results`, `fills`, `mismatches` per data-model.md, plus queries (including attempts by non-terminal status), then run sqlc in `backend/db/schema.sql` and `backend/db/queries.sql`
- [X] T013 Implement the `Store` port with sqlc in `backend/internal/adapters/sqlite/store.go`, with tests on a temp DB in `store_test.go`, including `InFlight` and ordering by time
- [X] T014 [P] Write failing signing test using the docs' GET and POST examples (research B1) in `backend/internal/adapters/bitkub/sign_test.go`
- [X] T015 Implement the Bitkub client core: servertime, signing, headers, JSON rendering of `amt` and `rat` without trailing zeros, per-endpoint `rate.Limiter` (below research B16), Bitkub error mapping (v3 numeric and v4 `code`), 429 handling in `backend/internal/adapters/bitkub/client.go`
- [X] T016 Implement `sizing` (THB amount to coin quantity at best ask, rounding to `Symbol.base_scale`, `Symbol.quote_scale` and `Symbol.price_step` (not `quantity_step`, research H10), minimum check against `Symbol.min_quote_size`; fields per `data-model.md Symbol.min_quote_size`, `Symbol.price_step`) with tests written first, including rounding edge cases and a no-float check in `backend/internal/core/sizing/sizing.go` and `sizing_test.go`
- [X] T017 Implement a fake `Exchange`, fake `Store` (with injectable errors) and fake `Clock` for core tests in `backend/internal/testutil/fakes.go`
- [X] T018 Implement the session holder implementing the `Session` port (credentials in memory, `data-model.md Session.budget_thb`, `Session.per_order_max_thb`, `Session.max_orders`, `Session.spent_thb`, kill switch, dry run, `Session.page_token`) in `backend/internal/adapters/httpapi/session.go`, with a test that nothing is written to disk and that `json.Marshal` of the session shows no secret
- [X] T019 [P] Write failing tests for the localhost guard: Host not `127.0.0.1:<port>` or `localhost:<port>` gives 403 `bad_host`; POST/DELETE with missing or foreign Origin gives 403 `bad_origin`; POST/DELETE without the right `X-Moon-Token` gives 403 `bad_token`; GET `/` serves `index.html` with the token substituted and no API returns the token, in `backend/internal/adapters/httpapi/guard_test.go` (FR-021)
- [X] T020 Implement the guard middleware and token generation and `index.html` token injection in `backend/internal/adapters/httpapi/guard.go`

**Checkpoint**: foundation ready.

## Phase 3: User Story 1 - Connect (P1)

**Goal**: verified, safe connection with balances shown.
**Independent test**: valid key shows balances; missing tick, bad key and wrong secret are refused in Thai.

- [X] T021 [P] [US1] Write failing contract test for `GET /api/v4/wallet/balances` parsing (strings to decimal) using a recorded fixture in `backend/internal/adapters/bitkub/balances_test.go`
- [X] T022 [US1] Implement `Balances` in `backend/internal/adapters/bitkub/balances.go` (research B9)
- [X] T023 [P] [US1] Write failing handler tests for `POST /api/connect`: refuses without `no_withdraw_confirmed`; refuses invalid `data-model.md Session.budget_thb`, `Session.per_order_max_thb` and `Session.max_orders`; refuses on verification failure; never echoes the key or secret, in `backend/internal/adapters/httpapi/connect_test.go`
- [X] T024 [US1] Implement `POST /api/connect`, `/api/disconnect`, `/api/state`, `/api/balances` per `contracts/http-api.md` in `backend/internal/adapters/httpapi/connect.go`
- [X] T025 [US1] Make every other `/api/*` route (all except connect, state and disconnect) return `401 not_connected` before a verified key exists in `backend/internal/adapters/httpapi/middleware.go`, with a test
- [X] T026 [P] [US1] Connect page: key, secret, "no withdrawal permission" tick, IP-whitelist reminder, budget, per-order max, max orders, dry-run toggle, balances table, all Thai, sending `X-Moon-Token` from the meta tag on every POST, in `web/app/page.tsx`, `web/app/components/Connect.tsx` and `web/app/lib/api.ts`
- [X] T027 [US1] Wire `main.go` once: load config, bind 127.0.0.1, apply the guard, serve the embedded `internal/webui/dist` and `/api`, graceful shutdown, in `backend/cmd/moon/main.go`

**Checkpoint**: US1 works alone.

## Phase 4: User Story 4 - Risk guard (P1, built before buy and sell)

**Goal**: every order passes one guard; each result is recorded with a reason.
**Independent test**: each failing condition blocks with the right reason.

- [X] T028 [P] [US4] Write failing table tests for `risk.Check` covering: kill switch; `Session.budget_thb` including the exact boundary (spent + new order + estimated fee equal to the budget passes, one satang (0.01 THB) over fails); `Session.per_order_max_thb`; `Session.max_orders`; minimum order; available balance; duplicate in-flight same coin and side; stale market data; untradable symbol; liquidity (spread above `Config.max_spread_pct`, volume below `Config.min_quote_volume_thb`, exact-boundary cases); `reconciled` (blocks buys when `Session.reconciled_at` is zero or older than `Config.reconcile_max_age`) and `unknown` attempts blocking buys; `Config.freshness_limit` for stale data (`data-model.md Config.freshness_limit`); a failing Store returning an error blocks buys (`data_error`); sells and cancels skip buy-only checks; dry-run attempts never count toward any check (one test). Also `risk.Spent` for `Session.spent_thb` using the canonical rule in `data-model.md` (buy: filled value + fee on filled value + unfilled remainder + estimated fee while `submitting`, `open`, `partially_filled` or `unknown`; on cancel only the filled part remains; `abandoned`, `rejected`, `failed` and dry runs count zero), and `risk.OrdersPlaced` (counts `submitting`, `open`, `partially_filled`, `filled`, `cancelled`, `unknown`; excludes `rejected`, `failed`, `abandoned` and dry runs). File: `backend/internal/core/risk/risk_test.go` and `budget_test.go`
- [X] T029 [US4] Implement `risk.Check` returning `[]RiskResult` (all checks evaluated, first failure decides) , `risk.Spent` and `risk.OrdersPlaced` (using `Store.Fills`) in `backend/internal/core/risk/risk.go` and `budget.go`; cite principles II and VI in comments. Also wire `risk.Spent` and `risk.OrdersPlaced` in `backend/cmd/moon/main.go` over `Store.NonTerminal` and `Store.Fills` (replacing the zero stubs) and open the SQLite store there, with a test proving a non-zero spend reaches `risk.Check`
- [X] T030 [P] [US4] Write failing test and implement `Symbols` (cached 5 min, `tradable`, filtered to `_thb` pairs only; a test that non-THB symbols are rejected, FR-019) in `backend/internal/adapters/bitkub/symbols.go` and `symbols_test.go`; fields per `data-model.md Symbol.min_quote_size`, `Symbol.quantity_step`, `Symbol.tradable`
- [X] T031 [P] [US4] Record a public ticker fixture first (no key needed), confirm the field names (research H8), then write the failing test and implement `Ticker` (bid, ask, 24h quote volume) in `backend/internal/adapters/bitkub/ticker.go` and `ticker_test.go`; cite `data-model.md Ticker.highest_bid`, `Ticker.lowest_ask`, `Ticker.quote_volume`
- [X] T032 [P] [US4] Write failing test and implement `BestAsk` and `BestBid` (`asks?lmt=1`, `bids?lmt=1`, timestamp for freshness) in `backend/internal/adapters/bitkub/quotes.go` and `quotes_test.go`
- [X] T033 [US4] Persist each guard result via `Store.SaveRiskResults`, per `data-model.md RiskResult.check`, in `backend/internal/core/risk/record.go` with a test using the fake store

## Phase 5: User Story 2 - Buy (P1)

**Goal**: preview, confirm, place a limit buy at the best ask.
**Independent test**: a dry-run buy and a smallest live buy produce an attempt with a Bitkub ID.

- [X] T034 [P] [US2] Write failing execution tests with the fake exchange: preview fetches a fresh ask and stores nothing; confirm re-fetches, rejects `price_moved` if the ask rose; double confirm creates one order; guard rejection sends nothing; dry run sends nothing; Bitkub rejection is recorded as `failed`; if saving the `submitting` attempt fails, no order is sent to Bitkub, in `backend/internal/core/execution/buy_test.go`
- [X] T035 [P] [US2] Write failing test for uncertain results: timeout after send leads to status `unknown`, then lookup in open orders by client ID (found, so `open`), not found in open orders then in history (found, `filled`, fill recorded), not found anywhere (stays `unknown`, buys blocked), and never a second place call, in `backend/internal/core/execution/uncertain_test.go` (`TestUncertainThenFound` etc.)
- [X] T036 [US2] Research H10 is settled for now (sizing uses `base_asset_scale`, `quote_asset_scale` and `price_step`, not `quantity_step`; confirmed only by the T069 live order). Implement `execution.Preview` (not persisted) and `execution.Place` (client ID UUID per `data-model.md OrderAttempt.id`, `submitting` saved before the call, status per `data-model.md OrderAttempt.status`, amounts per `OrderAttempt.amount_thb` and `OrderAttempt.amount_coin`, rejections per `OrderAttempt.reject_reason`; save the attempt row before its risk results, because `risk_results` has a foreign key to `attempts`) in `backend/internal/core/execution/execution.go`
- [X] T037 [US2] Implement uncertain-result recovery per research D10, recording any fills found per `data-model.md Fill.quantity`, `Fill.price`, `Fill.fee_thb`, in `backend/internal/core/execution/recover.go`
- [X] T038 [P] [US2] Write failing adapter test and implement `PlaceLimit` for place-bid (body `sym`, `amt`, `rat`, `typ:"limit"`, `client_id`; `ErrUncertain` on timeout or network error) in `backend/internal/adapters/bitkub/place.go` and `place_test.go`
- [X] T039 [P] [US2] Write failing adapter tests and implement `OpenOrders`, `OrderInfo`, `History` (keyset) in `backend/internal/adapters/bitkub/orders.go` and `orders_test.go`, noting that `amount` and `receive` swap meaning between buy and sell (research B6)
- [X] T040 [US2] Write the failing test first, then implement the client-side cancel after `Config.order_ttl` (`data-model.md Config.order_ttl`, FR-020): cancel, check `OrderInfo`, record any fill (`data-model.md Fill.quantity`, `Fill.price`, `Fill.fee_thb`), keep partial fills; dry run is a no-op; a restart loses the timer. Files: `backend/internal/core/execution/ttl_test.go` and `ttl.go`
- [X] T041 [US2] Implement `POST /api/preview`, `POST /api/orders` and `GET /api/symbols` per contracts with `preview_id` expiry in `backend/internal/adapters/httpapi/orders.go`, plus handler tests; cover `Config.preview_ttl` expiry and that a repeated confirm of the same `preview_id` returns the first result. **Gate**: register no order route (`/api/preview`, `/api/orders`) until the T029 wiring in `main.go` exists and its test passes
- [X] T042 [P] [US2] Buy form with coin selector (THB pairs from `/api/symbols`), the smallest accepted amount shown per coin, THB amount, preview (price, est. coin, est. fee labelled estimate), confirm button, Thai errors, in `web/app/components/Trade.tsx`

## Phase 6: User Story 3 - Sell (P1)

**Goal**: preview and place a limit sell at the best bid, amount or "all".
**Independent test**: sell "all" of a small holding; amount respects `quantity_step`.

- [X] T043 [P] [US3] Write failing tests: "all" uses available (not total) balance rounded down to step; amount above available is rejected in Thai; sell below minimum order value is rejected, in `backend/internal/core/execution/sell_test.go`
- [X] T044 [US3] Extend `execution.Preview` and `Place` for sells in `backend/internal/core/execution/execution.go`
- [X] T045 [US3] Add place-ask to the adapter in `backend/internal/adapters/bitkub/place.go` with a test
- [X] T046 [US3] Add the sell side and the "all" option to `web/app/components/Trade.tsx`

## Phase 7: User Story 5 - Open orders and cancel (P2)

**Goal**: list open orders and cancel one.
**Independent test**: place a resting order, see it, cancel it.

- [X] T047 [P] [US5] Write failing tests: cancel works while the kill switch is on; cancel of an unknown order shows Thai error 21; partial fill shown with filled amount; the coin set is coins with non-terminal local attempts plus coins with a non-zero balance and nothing else (FR-011); dry-run cancel never calls the exchange, in `backend/internal/core/positions/positions_test.go` (cancel-while-killswitch, dry-run cancel and fill-on-cancel tests live in `core/execution/cancel_test.go`, beside `Service.Cancel`, which reuses `applyInfo`)
- [X] T048 [P] [US5] Write failing adapter test and implement `Cancel` (`sym`, `id`, `sd`) in `backend/internal/adapters/bitkub/cancel.go` and `cancel_test.go`
- [X] T049 [US5] Implement `positions` (coin set, open-orders view from Bitkub, partial fills) in `backend/internal/core/positions/positions.go`
- [X] T050 [US5] Implement `GET /api/orders/open` and `POST /api/orders/{id}/cancel` in `backend/internal/adapters/httpapi/openorders.go`
- [X] T051 [P] [US5] Open-orders table with cancel buttons, and a note that orders on other coins are visible only through balances, in `web/app/components/OpenOrders.tsx`

## Phase 8: User Story 6 - Kill switch (P2)

**Goal**: one button blocks all new orders; cancels still work.
**Independent test**: switch on, buy and sell are blocked, cancel succeeds, switch off restores.

- [X] T052 [P] [US6] Write failing test that `Cancel` still works while the kill switch is on (blocking of `Preview` and `Place`, error `kill_switch_on`, is covered by T028 and T034), in `backend/internal/core/execution/killswitch_test.go`
- [X] T053 [US6] Implement `POST /api/kill-switch` and expose the state in `/api/state` in `backend/internal/adapters/httpapi/killswitch.go`
- [X] T054 [P] [US6] Kill-switch button, always visible, with the open-orders list beside it, in `web/app/components/KillSwitch.tsx`

## Phase 9: User Story 7 - History (P2)

**Goal**: every confirmed attempt is recorded and shown with its risk results.
**Independent test**: one placed, one rejected, one cancelled attempt all show full details.

- [X] T055 [P] [US7] Write failing test that rejected confirmations are stored with reason and no Bitkub ID, that dry-run attempts are marked, and that previews leave no record, in `backend/internal/core/execution/history_test.go`
- [X] T056 [US7] Implement `GET /api/history` (limit, before) in `backend/internal/adapters/httpapi/history.go`
- [X] T057 [P] [US7] History table with time, coin, side, amount, price, Bitkub ID, status, Thai reason in `web/app/components/History.tsx`

## Phase 10: User Story 8 - Reconciliation and resolving unknowns (P2)

**Goal**: local state matches Bitkub on connect and every 5 minutes; mismatches are recorded; stuck `unknown` attempts can be closed by the user.
**Independent test**: cancel an order on Bitkub; the next run corrects it and records a mismatch.

- [X] T058 [P] [US8] Write failing tests for `status_differs`, `unknown_on_bitkub`, `missing_on_bitkub`, resolving an `unknown` attempt, fills recorded during reconcile, the coin set from FR-014, that any reconciliation error resets `Session.reconciled_at` to zero so buys are blocked until the next successful run, and that a run older than `Config.reconcile_max_age` blocks buys (cutoff boundary), in `backend/internal/core/reconciliation/reconciliation_test.go` (the reset of `reconciled_at` on error is done and tested by the runner, `httpapi` `TestReconcileRunnerSuccessAllowsBuysErrorBlocksThem`)
- [X] T059 [P] [US8] Write failing tests for abandoning an attempt: only `unknown` can be abandoned; budget reservation is released (`data-model.md Session.spent_thb`); the action is recorded; if the order later appears on Bitkub, reconciliation records `appeared_after_abandon` and Bitkub's state wins and counts toward the budget again, in `backend/internal/core/execution/abandon_test.go` (`appeared_after_abandon` is tested in `reconciliation_test.go`)
- [X] T060 [US8] Implement `reconciliation.Run` (Bitkub wins; writes `Mismatch` per `data-model.md Mismatch.kind` including `appeared_after_abandon`; records fills per `data-model.md Fill.quantity`) in `backend/internal/core/reconciliation/reconciliation.go`
- [X] T061 [US8] Run it once after connect and on a `Config.reconcile_interval` ticker; stop it on disconnect; after each successful run call `Holder.SetReconciledAt(now)` (`data-model.md Session.reconciled_at`), and on any error call `SetReconciledAt` with the zero time; test that a successful run allows buys and an error blocks them; in `backend/internal/adapters/httpapi/reconcile.go`
- [X] T062 [US8] Implement `GET /api/mismatches` and show `reconciled_at` in the UI in `backend/internal/adapters/httpapi/mismatches.go` and `web/app/components/Mismatches.tsx`
- [X] T063 [US8] Implement abandon in `backend/internal/core/execution/abandon.go` and `POST /api/attempts/{id}/resolve` with the Thai confirmation in `backend/internal/adapters/httpapi/resolve.go`
- [X] T064 [US8] Show `unknown` attempts in History with an "abandon" button and the Thai confirmation text in `web/app/components/History.tsx`

## Phase 11: Polish and cross-cutting

- [X] T065 [P] Secret-leak test: run a full fake session, then grep logs, DB file, HTTP responses for the key and secret in `backend/internal/archtest/secrets_test.go` (lives in `backend/cmd/moon/secrets_test.go` so it can use the real `newServer` wiring, which package main keeps)
- [X] T066 [P] Check every user-facing string, including Bitkub errors, is Thai (script that scans `web/` and `thai/` for untranslated keys) in `backend/internal/thai/coverage_test.go`. At that time also add the v4 error codes listed in `rest-v4.md` to the table (T010's list) and make `thai.Must` fall back to a generic Thai message that includes the raw Bitkub code (FR-018)
- [X] T067 [P] Doc comments on all exported identifiers and principle references where rules exist; run `go vet` and `staticcheck` (if installed) (staticcheck is not installed; `go vet` is clean)
- [X] T068 Run `backend/scripts/build-ui.ps1`, then `go build ./cmd/moon`, and verify the page and token injection work and the server listens on 127.0.0.1 only (2026-12-19: page served with a 64-char token in the meta tag and never in API responses; listens on 127.0.0.1:<port> only; a 0.0.0.0 listen is refused at startup; no token, a foreign Host and a foreign Origin each get 403)
- [ ] T069 Run the full `quickstart.md`: dry run first, then the smallest live order with a small budget. **Gate**: no order route registered and no live order until the T029 wiring (`main.go` uses real `risk.Spent` and `risk.OrdersPlaced`) is tested, and no live order until T029, T035, T037, T040, T058, T059, T060, T061 and T065 have passed. Manual checks: preview shown in under 2 s and order sent in under 2 s after confirm (plan Performance Goals, excluding Bitkub latency); SC-001 (connect, preview and confirm a minimum-size buy in under 2 minutes) and SC-005 (cancel an open order within 3 clicks after the kill switch). Record the results and the H1 to H8 outcomes in `specs/001-live-trading-core/research.md`

## Dependencies and order

- Phase 1 then Phase 2 block everything. US1 depends on Phase 2. US4 (risk guard) is built before US2 and US3 because they call it. US2 before US3 (shared execution code). US5, US6, US7, US8 depend on US2 and are independent of each other. Polish last.
- Within each story: tests, then adapters and core, then HTTP, then UI.

## Parallel examples

- Phase 2: T007, T008, T009, T010, T011, T014, T019 together (T016 and T017 follow T009).
- US2: T034, T035, T038, T039, T042 together once T036's interfaces exist.
- After US2: US5, US6, US7, US8 can proceed in parallel by different people or sessions.

## Implementation strategy

- MVP is US1 + US4 + US2 (connect, guard, buy) with dry run, then the first smallest live buy once the T069 gate holds. Add US3 next so a position can be exited, then US5 and US6 before any larger budget. US7 and US8 complete the feature.
- Stop and test at each checkpoint.
