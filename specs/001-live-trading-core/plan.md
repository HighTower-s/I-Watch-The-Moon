# Implementation Plan: Live Trading Core on Bitkub

**Branch**: `001-live-trading-core` | **Date**: 2026-12-18 | **Spec**: [spec.md](./spec.md)

## Summary

A local Go server (127.0.0.1 only) that signs and sends real Bitkub THB spot orders on behalf of one user,
with a Next.js single page served from the same process. Every order passes a risk guard; every attempt is
stored in SQLite; local state is reconciled with Bitkub at connect and every 5 minutes. Research
([research.md](./research.md)) changed two spec points: the API cannot report a key's permissions (user
attests instead) and orders cannot be looked up by client ID (recovery matches open orders and history).
After analysis, liquidity is defined from the ticker, a localhost guard (Host, Origin, token) was added, and
budget accounting, the coin set and manual resolution of unknown attempts were specified.

## Technical Context

**Language/Version**: Go 1.27 (installed 1.27.5); TypeScript with Next.js (Node 24) for the UI

**Primary Dependencies**: `github.com/shopspring/decimal`, `golang.org/x/time/rate`, `modernc.org/sqlite`
(pure Go), `sqlc` for generated queries, stdlib `net/http` + `log/slog` + `embed`. No router library.

**Storage**: SQLite file (history, attempts, fills, mismatches). No secrets stored.

**Testing**: `go test` (table tests, fakes for ports, recorded Bitkub fixtures); Vitest only if UI logic grows.

**Target Platform**: Windows 11 local machine, single process, `127.0.0.1:<port>`.

**Project Type**: web application (Go backend + static Next.js frontend served by the backend).

**Performance Goals**: preview in under 2 s; order placed within 2 s of confirm excluding Bitkub latency.

**Constraints**: stay under Bitkub rate limits (research B16); market data older than 10 s blocks buys;
no secrets in logs, errors, DB or browser responses.

**Scale/Scope**: one user; tens of orders per day; one page with 6 components (connect, trade, open orders,
history, kill switch, mismatches).

## Constitution Check

*GATE: passed before Phase 0; re-checked after Phase 1 design. No violations.*

- **I Safety of funds**: session budget, per-order max and max order count are set at connect and enforced in
  `risk`; spent budget follows data-model Session.spent_thb (unknown buys count in full); no timers or loops place orders in this feature. The connect step requires the no-withdrawal tick (D7).
- **II Fail closed**: the guard rejects buys on missing/stale data, any adapter or DB error, an `unknown` attempt,
  or a failed reconciliation. Sells and cancels bypass only the buy-only checks.
- **III Exchange is truth**: `reconciliation` runs at connect and every 5 min; Bitkub overwrites local state and a
  `mismatch` row is stored.
- **IV Exits independent of AI**: there is no AI in this feature; the timeout cancel and exits are plain code.
- **V AI proposes**: not used here. The preview-then-confirm flow is implemented for manual orders and is the
  seam feature 002 will reuse.
- **VI Risk guard**: single `risk.Check` function with the constitution's checks plus max order count; tradable
  comes from the symbols endpoint and liquidity from the ticker (spread and 24h quote volume, thresholds in
  Config, hypothesis H7); the result and reason are stored per attempt.
- **VII Idempotent execution**: client ID on every order; uncertain results go through the recovery flow in
  research D10 before any retry; no automatic resend.
- **VIII Money correctness**: `decimal` only; entry price from best ask, exit from best bid; no indicators here.
- **IX Ports and adapters**: `core/*` imports only `domain`, the stdlib and `shopspring/decimal`, never `net/http`, the SQLite driver or
  the Bitkub client; enforced by `TestCoreImports` (see Project Structure).
- **X Test-first**: tasks put tests before code for risk, sizing, execution, positions and reconciliation, with
  rejection, partial fill and uncertain-result cases.
- **XI Secrets in memory**: `Credentials` lives in one in-memory holder; redacting `slog` values; the connect
  response never echoes secrets; the server binds to 127.0.0.1 and rejects bad Host, bad Origin and a missing
  session token (FR-021); the IP whitelist reminder is on the connect form.
- **XII Small live first**: dry run for every action (D6); the buy form shows the smallest accepted amount per coin
  and the session budget caps all live orders; dry-run cancel is a no-op.
- **XIII Everything recorded**: attempts, risk results, orders, fills, cancels and mismatches are stored with
  timestamps; the instruction/Q&A parts belong to feature 002.
- **XIV Thai first**: all UI text and Bitkub error mappings are in a Thai message table; code and logs are English.
- **XV Honest evaluation**: reports are out of scope here; history keeps fees and rejections so reports can follow.
- **XVI Simplicity**: stdlib router and logger; one extra dependency for SQLite only because the DB is required;
  abstractions are only the ports.
- **XVII Comments**: doc comments on exported identifiers; comments cite principles (e.g. `// Principle II`).

## Project Structure

### Documentation (this feature)

```text
specs/001-live-trading-core/
├── spec.md
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── http-api.md      # local HTTP API used by the UI
│   └── ports.md         # Go interfaces between core and adapters
└── tasks.md             # created by /speckit-tasks
```

### Source Code (repository root)

```text
backend/
├── cmd/moon/main.go                  # wiring, config, 127.0.0.1 bind, serves embedded UI + /api
├── internal/
│   ├── domain/                       # types: Order, Attempt, Fill, Balance, Symbol, errors (no I/O)
│   ├── core/
│   │   ├── risk/                     # risk.Check
│   │   ├── sizing/                   # amount, step and minimum rounding with decimal
│   │   ├── execution/                # preview, place, cancel, uncertain-result recovery, ttl cancel
│   │   ├── positions/                # balances and open-order view, partial fills
│   │   └── reconciliation/           # compare local vs Bitkub, record mismatches
│   ├── adapters/
│   │   ├── bitkub/                   # signing, rate limits, endpoints, error mapping
│   │   ├── sqlite/                   # sqlc-generated queries + migrations
│   │   └── httpapi/                  # handlers, JSON, host/origin/token guard, session holder
│   ├── webui/dist/                   # copy of web/out (build step), embedded with go:embed
│   └── thai/                         # Thai message table
├── db/{schema.sql,queries.sql,sqlc.yaml,embed.go}   # embed.go exposes schema.sql to the sqlite adapter
├── scripts/build-ui.ps1              # next build, then copy web/out -> internal/webui/dist
└── internal/archtest/imports_test.go # TestCoreImports: fails if core/* imports forbidden packages
web/                                  # Next.js app, `output: 'export'`; dev proxy /api -> Go
```

`go:embed` cannot read outside the Go module, so the UI build is copied into `backend/internal/webui/dist`
before `go build`; `index.html` carries a `__MOON_TOKEN__` placeholder that the server replaces on each page load.

**Structure Decision**: web application, single Go module in `backend/`, UI in `web/`. `internal/archtest`
walks `core/...` with `go list -deps` and fails on `net/http`, `modernc.org/sqlite` and `adapters/...`.

## Complexity Tracking

No violations. One thing to note: `modernc.org/sqlite` and `sqlc` are the only non-stdlib dependencies beyond
`decimal` and `x/time/rate`, which the user named.
