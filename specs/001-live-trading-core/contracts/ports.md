# Ports (Go interfaces owned by `core`, implemented by `adapters`)

Core packages import only `internal/domain`, the standard library and `shopspring/decimal`. Method names are indicative; types are
`domain` types with `decimal.Decimal` for money.

```go
// Exchange: implemented by adapters/bitkub. All methods take a context and return domain errors.
type Exchange interface {
    Symbols(ctx) ([]Symbol, error)                    // min_quote_size, steps, tradable
    BestAsk(ctx, coin) (Quote, error)                 // asks?lmt=1
    BestBid(ctx, coin) (Quote, error)                 // bids?lmt=1
    Ticker(ctx, coin) (Ticker, error)                 // bid, ask, 24h quote volume (liquidity check)
    Balances(ctx) ([]Balance, error)                  // v4 wallet/balances
    PlaceLimit(ctx, req PlaceRequest) (Placed, error) // returns ErrUncertain on timeout/network error
    Cancel(ctx, coin, side, orderID) error
    OpenOrders(ctx, coin) ([]ExchangeOrder, error)
    OrderInfo(ctx, coin, side, orderID) (ExchangeOrder, error)
    History(ctx, coin, since time.Time) ([]ExchangeOrder, error) // keyset pagination
}

// Store: implemented by adapters/sqlite.
type Store interface {
    SaveAttempt(ctx, Attempt) error
    UpdateAttempt(ctx, id string, status Status, bitkubID, rejectReason string) error
    SaveRiskResults(ctx, attemptID string, []RiskResult) error
    SaveFill(ctx, Fill) error
    SaveMismatch(ctx, Mismatch) error
    Attempts(ctx, limit int, before time.Time) ([]Attempt, error)
    InFlight(ctx, coin string, side Side) (bool, error)
    Fills(ctx, attemptID string) ([]Fill, error)       // for risk.Spent (partial fills)
    NonTerminal(ctx) ([]Attempt, error)                // submitting, open, partially_filled, unknown
}

// Clock: now(), after(d), afterFunc(d, f) (the order TTL cancel). Fake in tests; the fake runs afterFunc inline in Advance.
// Session: read-only port used by core; implemented by httpapi's session holder.
type Session interface {
    Budget() decimal.Decimal; PerOrderMax() decimal.Decimal; MaxOrders() int
    Spent() decimal.Decimal; // calls risk.Spent over attempts loaded from the Store
     OrdersPlaced() int  // derived from attempts (risk.OrdersPlaced), like Spent
    KillSwitch() bool; DryRun() bool
    ReconciledAt() time.Time // zero = never since connect; risk blocks buys when zero or older than Config.reconcile_max_age
}
```

Contract tests: `adapters/bitkub` is tested against recorded fixtures for signing (known-answer from the
docs' examples), place-bid body rendering (no trailing zeros), error-code mapping, and symbol casing (H5).
