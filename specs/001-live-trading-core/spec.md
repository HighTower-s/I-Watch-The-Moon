# Feature Specification: Live Trading Core on Bitkub

**Feature Branch**: `001-live-trading-core`

**Created**: 2026-12-18

**Status**: Draft

**Input**: User description: "Feature 001: Live trading core on Bitkub. A single user runs the app locally, enters a Bitkub API key and secret in the web page (held in memory only), and can place and cancel real orders on THB spot pairs, with every order passing a risk guard."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Connect to Bitkub (Priority: P1)

The user opens the local web page and enters their Bitkub API key and secret. The app verifies them and shows THB and coin balances. If verification fails, or the user has not confirmed the key has no withdrawal permission, the app refuses to connect and explains why in Thai.

**Why this priority**: Nothing else works without a verified, safe connection. Requiring the no-withdrawal confirmation protects funds.

**Independent Test**: Enter a valid trade-only key with the confirmation ticked and see balances; enter an invalid key, and a valid key without the tick, and see a Thai refusal in each case.

**Acceptance Scenarios**:

1. **Given** the app has just started, **When** the user submits a valid key without withdrawal permission, **Then** the app shows THB and coin balances and enables trading.
2. **Given** the app has just started, **When** the user submits without ticking the "no withdrawal permission" confirmation, **Then** the app refuses to connect and explains in Thai why.
3. **Given** the app has just started, **When** verification fails (bad credentials, network error), **Then** the app refuses to connect and explains in Thai; trading stays disabled.
4. **Given** a connected session, **When** the server restarts, **Then** the key is gone, trading is disabled, and the user must re-enter it.

---

### User Story 2 - Buy with preview and confirmation (Priority: P1)

The user chooses a coin and a THB amount. The buy form shows the smallest amount Bitkub accepts for that coin. The app shows a preview (price, estimated coin amount, fee estimate). On confirmation, the app places the buy order on Bitkub. A buy order that is still unfilled after 60 seconds (configurable) is cancelled by the app.

**Why this priority**: Buying is the core action of the product.

**Independent Test**: Preview and confirm a minimum-size buy; the order appears on Bitkub and in history.

**Acceptance Scenarios**:

1. **Given** a connected session, **When** the user enters a coin and THB amount, **Then** a preview shows the price (current best ask), estimated coin amount and fee estimate.
2. **Given** a preview, **When** the user confirms and the risk guard passes, **Then** the order is placed on Bitkub and shown with its status.
3. **Given** a preview, **When** the user does not confirm, **Then** no order is placed and nothing is stored.
4. **Given** a placed limit order that is still unfilled after the time limit (default 60 s), **When** the limit passes, **Then** the app cancels it, confirms the final status with Bitkub, and records the cancel; any partial fill is kept and recorded.

---

### User Story 3 - Sell with preview and confirmation (Priority: P1)

The user chooses a coin and an amount or "all". The app shows a preview (priced at the best bid) and, on confirmation, places the sell order.

**Why this priority**: Without selling, the user cannot exit a position.

**Independent Test**: Sell a small held amount and "all" of a coin; both previews and orders are correct.

**Acceptance Scenarios**:

1. **Given** a held coin, **When** the user chooses "all", **Then** the preview shows the full available quantity at the best bid.
2. **Given** a preview, **When** the user confirms, **Then** the sell order is placed on Bitkub.
3. **Given** a requested amount above the available balance, **When** the user previews, **Then** the app explains in Thai that the balance is insufficient.

---

### User Story 4 - Risk guard before every order (Priority: P1)

Before any order is sent, the app checks: kill switch off, session budget and maximum order count not exceeded, amount within the per-order maximum and at or above Bitkub's minimum order, enough available balance, no duplicate in-flight order for the same coin and side, fresh market data, and that the coin is tradable and liquid enough. A failed check blocks the order and states the reason in Thai.

**Why this priority**: The product trades real money; the guard is what keeps it safe.

**Independent Test**: Trigger each check separately and confirm the order is blocked with the right reason and the attempt is recorded.

**Acceptance Scenarios**:

1. **Given** each single failing condition, **When** the user confirms an order, **Then** no order is sent and the Thai reason names that condition.
2. **Given** all checks pass, **When** the user confirms, **Then** the order proceeds.
3. **Given** market data is older than the freshness limit or unavailable, **When** the user tries to buy, **Then** the buy is blocked.
4. **Given** a coin whose bid-ask spread is above the spread limit or whose 24-hour THB volume is below the volume limit, **When** the user tries to order it, **Then** the order is blocked with the Thai reason.

---

### User Story 5 - Open orders and cancel (Priority: P2)

The user sees a list of open orders and can cancel any one of them.

**Why this priority**: Control over resting orders is needed, but it comes after placing them.

**Independent Test**: Place a resting order, see it listed, cancel it, see it removed and recorded.

**Acceptance Scenarios**:

1. **Given** open orders on Bitkub, **When** the user opens the list, **Then** each shows coin, side, price, amount and filled amount.
2. **Given** an open order, **When** the user cancels it, **Then** Bitkub cancels it and the list and history update.

---

### User Story 6 - Kill switch (Priority: P2)

One button stops all new orders immediately. Open orders stay listed so the user can cancel them. Cancels remain allowed.

**Why this priority**: The emergency stop for a real-money tool.

**Independent Test**: Press the switch, try a buy and a sell, see both blocked, then cancel an open order successfully.

**Acceptance Scenarios**:

1. **Given** the kill switch is pressed, **When** the user tries any new order, **Then** it is blocked with a Thai reason.
2. **Given** the kill switch is on, **When** the user cancels an open order, **Then** the cancel succeeds.
3. **Given** the kill switch is on, **When** the user turns it off explicitly, **Then** new orders are allowed again.

---

### User Story 7 - History (Priority: P2)

Every order attempt is recorded with time, coin, side, amount, price, Bitkub order ID, status and the risk-guard result, including rejections and reasons.

**Why this priority**: Required for trust, review and reconciliation.

**Independent Test**: Make one placed, one rejected and one cancelled attempt; all three appear with full details.

**Acceptance Scenarios**:

1. **Given** a rejected attempt, **When** the user views history, **Then** it appears with the rejection reason and no Bitkub order ID.
2. **Given** a placed order, **When** the user views history, **Then** it shows the Bitkub order ID and current status.

---

### User Story 8 - Reconciliation with Bitkub (Priority: P2)

On startup (after connecting) and every 5 minutes, the app compares its local orders with Bitkub's open orders and history. Bitkub wins, and any mismatch is recorded and visible.

**Why this priority**: Keeps the display honest after crashes, uncertain results and manual actions on Bitkub.

**Independent Test**: Cancel an order directly on Bitkub; within one cycle the local record matches Bitkub and a mismatch is recorded.

**Acceptance Scenarios**:

1. **Given** a local order that Bitkub shows as filled or cancelled, **When** reconciliation runs, **Then** local status is corrected and the mismatch is recorded.
2. **Given** an order on Bitkub unknown locally, **When** reconciliation runs, **Then** it is added locally and the mismatch is recorded.
3. **Given** reconciliation cannot reach Bitkub, **When** it fails, **Then** new buys are blocked until it succeeds.
4. **Given** an attempt in `unknown` state that Bitkub does not show, **When** the user confirms in Thai "I checked the Bitkub app and this order does not exist", **Then** the attempt is marked abandoned, its budget reservation is released, and the action is recorded.
5. **Given** an abandoned attempt whose order later appears on Bitkub, **When** reconciliation runs, **Then** Bitkub wins, the attempt takes Bitkub's state, and a mismatch is recorded.

---

### Edge Cases

- Network error or timeout after sending an order: the app does not resend blindly. It first checks Bitkub by client order ID or open orders, then records what it found.
- Partial fills: filled and remaining amounts are shown and recorded; the order stays open until done or cancelled.
- Bitkub rejects an order: the Bitkub error is shown in Thai and recorded.
- Session expires or the server restarts: the key is gone, the user must re-enter it, and nothing trades until then.
- Amount below Bitkub's minimum order: blocked by the risk guard with a Thai reason.
- Coin delisted or suspended: orders for it are blocked; existing orders can still be cancelled.
- Double-click or repeated confirm: only one order is created.
- A web page from another site tries to call the local server: requests with a wrong Host, a missing or foreign Origin, or no session token are rejected.
- Dry run: cancel does nothing on Bitkub, and dry-run attempts never count toward any guard check.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST accept a Bitkub API key and secret through the web page, keep them in server memory only, and never store, log, display again or return them to the browser.
- **FR-002**: The system MUST verify credentials with a balance call, show THB and coin balances, and refuse to connect when verification fails. Because Bitkub offers no way to read a key's permissions, the user MUST tick a confirmation that the key has no withdrawal permission before connecting; without it the app refuses to connect. All refusals have a Thai explanation.
- **FR-003**: The system MUST NOT place, preview-for-confirm or cancel any order until a key is verified in the current server run.
- **FR-004**: The user MUST be able to preview a buy (best ask price, estimated coin amount, fee estimate) from a coin and THB amount, and confirm it. The buy form MUST show the smallest amount Bitkub accepts for each coin. Previews are not stored.
- **FR-005**: The user MUST be able to preview a sell (best bid price) from a coin and an amount or "all", and confirm it.
- **FR-006**: No order MUST be sent without an explicit user confirmation of its preview.
- **FR-007**: Every order MUST pass the risk guard: kill switch off; session budget not exceeded (spent + new order amount + estimated fee must be at or below the budget); maximum order count not exceeded; amount within the per-order maximum and at or above Bitkub's minimum order; sufficient available balance; no duplicate in-flight order for the same coin and side; fresh market data; coin tradable; coin liquid enough, meaning (ask - bid) / ask is at most `max_spread_pct` (default 1.0) and 24-hour quote volume is at least `min_quote_volume_thb` (default 1,000,000), both from the ticker. Dry-run attempts never count toward any check.
- **FR-008**: The user MUST set a session budget (total THB for new buys in this session), a per-order maximum and a maximum order count when connecting; orders above any of them MUST be blocked, where an order is above the budget when spent + new order amount + estimated fee exceeds it (equal passes). Spent budget for a buy is the filled value + fee on filled value + (unfilled remainder + estimated fee) while the attempt is `submitting`, `open`, `partially_filled` or `unknown`; on cancel only the filled part remains; `abandoned`, `rejected`, `failed` and dry-run attempts never count. The first live use SHOULD default to the smallest amount Bitkub accepts.
- **FR-009**: The system MUST place no new buy orders when data is missing, stale or inconsistent, or on any exchange or database error. Sells and cancels MAY still run.
- **FR-010**: Each order MUST carry a client-generated unique ID. After an uncertain result the system MUST check Bitkub before any retry and MUST NOT create a duplicate.
- **FR-011**: The user MUST be able to list open orders (coin, side, price, amount, filled) and cancel any one. The list covers coins with a non-terminal local attempt and coins with a non-zero balance; orders on other coins are visible only through balances. In dry run, cancel does nothing on Bitkub.
- **FR-012**: A kill switch button MUST block all new orders immediately, keep cancels available, and require an explicit action to turn off.
- **FR-013**: The system MUST record every confirmed order attempt, and every rejected confirmation, with time, coin, side, amount, price, Bitkub order ID, status and risk-guard result with reason, including rejections.
- **FR-014**: The system MUST reconcile local orders with Bitkub's open orders and history after connecting and every 5 minutes, for the same coin set as FR-011 (orders on other coins are visible only through balances); Bitkub wins; each mismatch MUST be recorded.
- **FR-015**: All money and quantities MUST use decimal arithmetic, never floating point.
- **FR-016**: The server MUST accept connections from the local machine only.
- **FR-017**: Secrets MUST NOT appear in logs, errors or stored data.
- **FR-018**: All user-facing text, including Bitkub error messages shown to the user, MUST be in Thai. A Bitkub error code with no specific Thai text falls back to a generic Thai message that includes the raw Bitkub code.
- **FR-019**: Only THB spot pairs MUST be tradable; other pairs MUST be unavailable.
- **FR-020**: The system MUST cancel a limit order that is still unfilled after `order_ttl` (default 60 seconds, configurable), confirm the final status with Bitkub, and keep and record any partial fill.
- **FR-021**: The server MUST reject any request whose Host is not `127.0.0.1:<port>` or `localhost:<port>`; MUST reject state-changing requests whose Origin is missing or does not match; and MUST require a random per-process session token on every POST and DELETE, served only to same-origin page loads.
- **FR-022**: The user MUST be able to mark an `unknown` attempt as abandoned after a Thai confirmation that they checked the Bitkub app and the order does not exist. This releases its budget reservation and is recorded. If the order later appears on Bitkub, reconciliation records a mismatch and Bitkub wins.

### Key Entities

- **Session**: One run with a verified key; holds the session budget, per-order maximum, maximum order count, spent amount and kill switch state. Not persisted with secrets.
- **Order attempt**: A requested buy or sell with client order ID, coin, side, amount, price, Bitkub order ID, status and risk-guard result.
- **Risk-guard result**: The outcome of each check for an attempt, with a reason for any failure.
- **Fill**: A full or partial execution of an order, with quantity, price and fee.
- **Balance**: Available and reserved amounts of THB and each coin, as reported by Bitkub.
- **Reconciliation mismatch**: A recorded difference between local state and Bitkub, with what was corrected.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A user can connect, preview and confirm a minimum-size buy in under 2 minutes.
- **SC-002**: 100% of order attempts, including rejected ones, appear in history with a reason or Bitkub order ID.
- **SC-003**: In testing with each risk-guard condition failing in turn, 100% of such orders are blocked and none reach Bitkub.
- **SC-004**: Across simulated timeouts and network errors after sending, 0 duplicate orders are created.
- **SC-005**: After pressing the kill switch, 0 new orders are accepted, and the user can cancel an open order within 3 clicks.
- **SC-006**: A mismatch between local state and Bitkub is corrected and recorded within one reconciliation cycle (5 minutes).
- **SC-007**: No secret appears in any log, stored data or browser response in a review of a full session.
- **SC-008**: Every user-facing message, including error messages, is in Thai.

## Assumptions

- A single user runs the app on their own machine; no multi-user support.
- There is no idle timeout; the key is cleared only by disconnect or process restart.
- Bitkub does not expose a key's permissions (confirmed in research), so the user attests that the key has no withdrawal permission; minimum order sizes, order status by ID, open orders, history and best bid/ask are available.
- The user enters the session budget and per-order maximum at connect time; no default budget is applied beyond the smallest-amount guidance for first use.
- Market data counts as fresh within 10 seconds; it is fetched anew for every preview and again just before placing.
- A server restart clears the session, including the kill switch state; the user re-enters the key and sets the session budget again.
- Order type is limit at the previewed price (best ask for buys, best bid for sells); other order types are out of scope. Unfilled orders are cancelled after 60 s (hypothesis H2).
- The liquidity limits (spread 1.0%, 24h volume 1,000,000 THB) and the 10 s freshness limit are hypotheses to be tuned after first live runs.
- Order history is stored locally; secrets never are.
- Out of scope: AI, natural-language rules, automatic scanning, overnight runs (feature 002); reports; image patterns; multiple users.
