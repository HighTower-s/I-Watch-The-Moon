<!--
Sync Impact Report (temporary; remove before commit)
Version change: (unfilled template) → 1.0.0
Modified principles: none (initial adoption)
Added: Principles I–XVII; "Technology & Security Constraints"; "Development Workflow & Quality Gates"; Governance
Removed: template placeholder sections
Deferred: none
Note: resolve-template.ps1 could not run (PowerShell execution policy); the core
constitution-template.md was used directly. No project-level template overrides were found.
-->
# I Watch The Moon Constitution

I Watch The Moon is a personal, single-user, locally run tool that connects to the Bitkub exchange
(THB spot pairs only). The user trades through a web page, first by placing orders directly and
later by giving instructions in Thai that an AI turns into structured rules; the user confirms and
code executes. The MVP trades with real money. Every principle below follows from that.

## Core Principles

### I. Safety of Funds
Every live action MUST be bounded by a session budget, a per-order amount, a maximum order count
and, for automated rules, an end time. Nothing unbounded may run. The Bitkub API key MUST NOT have
withdrawal permission.

### II. Fail Closed
On missing, stale or inconsistent data, or any exchange, database or AI error, the system MUST place
no new buy orders. Exits and cancels MAY still run.

### III. Exchange Is the Source of Truth
Balances, orders and fills come from Bitkub. Local state MUST be reconciled at startup and
periodically. When local state and Bitkub disagree, Bitkub wins and the mismatch MUST be recorded.

### IV. Exits Do Not Depend on AI
Exit checks and cancels MUST run in code without calling the AI.

### V. AI Proposes, Human Confirms, Code Executes
The AI MAY only produce a rule (JSON matching a versioned schema) and clarifying questions. It MUST
NOT call exchange APIs, MUST NOT see API keys, and MUST NOT decide amounts the user did not state.
Nothing runs until the user confirms a preview showing coins, amount per order, total budget,
conditions and end time. Invalid AI output MUST be rejected and the user asked again.

### VI. Every Order Passes the Risk Guard
No order is placed unless all of these hold: kill switch off; session budget not exceeded; amount at
or above Bitkub's minimum order; sufficient available balance; no duplicate in-flight order for the
same coin and side; fresh market data; coin tradable and liquid enough. Each result, with its
reason, MUST be recorded.

### VII. Idempotent Execution
Each order MUST carry a client-side ID. After an uncertain result (timeout, network error) the
system MUST check Bitkub before any retry and MUST NOT create a duplicate order.

### VIII. Money Correctness
All money and quantities MUST use decimal arithmetic, never floats. Indicators MUST use closed
candles only. The entry price for sizing and previews is the current best ask; for sells, the best
bid.

### IX. Ports and Adapters
Core packages (rules, risk, execution, positions, reconciliation) MUST NOT import the Bitkub client,
the AI client, the database driver or net/http. They depend on interfaces.

### X. Test-First for Money Paths
Risk guard, sizing, order execution, position state and reconciliation MUST have tests written
before the code. Tests MUST cover rejections, partial fills and uncertain results.

### XI. Secrets in Memory Only
Bitkub API keys are entered at startup and held in server memory. They MUST NOT be written to disk,
database, logs, error messages or analytics, MUST NOT be sent to the browser after entry, and MUST
NOT be sent to the AI. The server MUST bind to 127.0.0.1 only. An IP whitelist on the key is
required.

### XII. Small Live First
Dry run MUST be available for every action, but the MVP trades live. First live orders MUST use the
smallest amount Bitkub accepts, and a session budget cap applies to all live actions.

### XIII. Everything Is Recorded
Each instruction, clarifying question and answer, confirmed rule, risk-guard result (with reason),
order, fill and cancel MUST be stored with a timestamp and be convertible into a session report.

### XIV. Thai First
All user-facing text, errors and confirmations MUST be in Thai. Rule fields, code, logs and
identifiers MUST be in English.

### XV. Honest Evaluation
Reports MUST show losses, fees, rejected orders and a comparison with buy-and-hold BTC. Reports MUST
NOT make profit claims from too few trades.

### XVI. Simplicity
Choose the simplest design that meets the spec, not the shortest code. No abstraction until it has
two uses, except ports. Dead code MUST be removed. Prefer the Go standard library.

### XVII. Comments Explain Why, Not What
Exported Go identifiers MUST have doc comments. Comments that only restate the code are not allowed.
When a rule exists because of a principle, the comment MUST reference that principle.

## Technology & Security Constraints

- Language: Go, standard library first (XVI). Scope: Bitkub THB spot pairs only; single user; local
  execution; no remote access (XI).
- Core packages depend on interfaces; adapters for Bitkub, AI, database and HTTP live outside core
  (IX).
- Secrets handling and network binding are governed by XI and are not configurable.

## Development Workflow & Quality Gates

- Money-path code follows test-first (X); a change is not complete until those tests pass.
- Every plan includes a Constitution Check (see Governance) before design and again after.
- Any new live capability is first exercised in dry run and then with the smallest accepted amount
  under a session budget cap (XII).

## Governance

This constitution overrides plans, specs and tasks. When they conflict, the constitution wins and
the conflicting artifact MUST be fixed.

- **Amendments**: Any change to principles I, II, V, VI, VII or XI requires an explicit amendment
  that states the reason. Other changes MUST be documented in the same way but need no separate
  justification beyond a clear description.
- **Versioning**: Semantic versioning. MAJOR for removing or redefining a principle in a
  backward-incompatible way; MINOR for adding a principle or materially expanding guidance; PATCH
  for wording and clarifications.
- **Constitution Check**: Every plan MUST include a Constitution Check listing each principle (I–XVII)
  and how the design satisfies it. Unjustified violations block the plan.
- **Compliance review**: Each change is reviewed against the principles before merge; complexity
  beyond XVI MUST be justified in writing.

**Version**: 1.0.0 | **Ratified**: 2026-12-18 | **Last Amended**: 2026-12-18
