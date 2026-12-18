# Quickstart: validating Live Trading Core

Prerequisites: Go 1.27, Node 24, a Bitkub API key with trade permission only, IP whitelist set to this machine,
`fee_rate` copied from https://www.bitkub.com/fee/cryptocurrency into `config.json` (see data-model Config).

1. Build the UI: `powershell -ExecutionPolicy Bypass -File backend/scripts/build-ui.ps1` (runs `npm ci` and `npm run build` in `web/`, then copies `web/out` into `backend/internal/webui/dist`).
2. Run: `cd backend && go run ./cmd/moon -config ../config.json`. Expect "listening on 127.0.0.1:<port>" and
   a refusal if `listen` is any other host.
3. Automated checks: `cd backend && go test ./...` (includes `TestCoreImports`, risk, sizing, execution,
   reconciliation, signing fixtures).
4. **Connect refusals** (US1): submit without the no-withdrawal tick, then with a wrong secret. Expect Thai refusals and no trading.
5. **Dry run** (US2, US4): connect with `dry_run` on, preview and confirm a buy. Expect history to show
   `dry_run` and nothing on Bitkub.
6. **Smallest live order** (US2, US5, US7): connect with a small budget, buy the smallest accepted amount of a
   liquid coin, see it in open orders (or filled), cancel an unfilled order, and see all in history.
7. **Risk guard** (US4): try each failing condition (kill switch, over budget, below minimum, no balance,
   double click, stale data by pausing network) and read the Thai reason in history.
8. **Kill switch** (US6): turn on, try buy and sell (blocked), cancel an open order (allowed), turn off.
9. **Uncertain result** (edge case): use the fake-exchange test `execution/TestUncertainThenFound` to see
   no resend; optionally unplug the network right after confirm on a live run and watch the attempt go `unknown`
   then resolve.
10. **Reconcile** (US8): cancel an open order on the Bitkub site, wait up to 5 minutes, see a `status_differs`
    mismatch and the local status corrected.
11. **Localhost guard** (FR-021): a POST to `/api/kill-switch` without the token returns 403; a request with `Host: evil.example` returns 403; a POST with a foreign `Origin` returns 403.
12. **Unknown attempt and liquidity** (FR-022, FR-007): with the fake exchange force an `unknown` attempt, resolve it with the Thai confirmation, and see the budget released and a history entry. Set `min_quote_volume_thb` above a coin's volume and see the buy blocked with the Thai reason.
13. **Restart** (edge): stop and restart the server; expect nothing to trade until the key is re-entered.
14. **Secrets**: search logs, the SQLite file and browser network responses for the key and secret; expect none.
15. **Manual checks**: SC-001 (connect, preview and confirm a minimum-size buy in under 2 minutes) and SC-005 (cancel an open order within 3 clicks after the kill switch).
