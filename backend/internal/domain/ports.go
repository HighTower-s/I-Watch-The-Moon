package domain

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
)

// Exchange is implemented by adapters/bitkub. PlaceLimit returns ErrUncertain on timeout or network error.
type Exchange interface {
	Symbols(ctx context.Context) ([]Symbol, error)
	BestAsk(ctx context.Context, coin string) (Quote, error)
	BestBid(ctx context.Context, coin string) (Quote, error)
	Ticker(ctx context.Context, coin string) (Ticker, error)
	Balances(ctx context.Context) ([]Balance, error)
	PlaceLimit(ctx context.Context, req PlaceRequest) (Placed, error)
	Cancel(ctx context.Context, coin string, side Side, orderID string) error
	OpenOrders(ctx context.Context, coin string) ([]ExchangeOrder, error)
	OrderInfo(ctx context.Context, coin string, side Side, orderID string) (ExchangeOrder, error)
	History(ctx context.Context, coin string, since time.Time) ([]ExchangeOrder, error)
}

// Store is implemented by adapters/sqlite. It holds history only, never secrets.
type Store interface {
	SaveAttempt(ctx context.Context, a Attempt) error
	// UpdateAttempt sets the status; an empty bitkubID or rejectReason keeps the stored one. ErrNotFound if the id is unknown.
	UpdateAttempt(ctx context.Context, id string, status Status, bitkubID, rejectReason string) error
	SaveRiskResults(ctx context.Context, attemptID string, rs []RiskResult) error
	SaveFill(ctx context.Context, f Fill) error
	SaveMismatch(ctx context.Context, m Mismatch) error
	// Attempts returns newest first, created before `before` (zero means no bound).
	Attempts(ctx context.Context, limit int, before time.Time) ([]Attempt, error)
	// InFlight reports a live (not dry-run) non-terminal attempt on the coin and side.
	InFlight(ctx context.Context, coin string, side Side) (bool, error)
	// Fills returns the recorded fills of one attempt, oldest first (risk.Spent counts partial fills).
	Fills(ctx context.Context, attemptID string) ([]Fill, error)
	// NonTerminal returns every attempt that can still change on Bitkub, oldest first.
	NonTerminal(ctx context.Context) ([]Attempt, error)
	// RiskResults returns the guard results saved for one attempt, in check order.
	RiskResults(ctx context.Context, attemptID string) ([]RiskResult, error)
	// ListMismatches returns reconciliation mismatches, newest first (limit <= 0: all).
	ListMismatches(ctx context.Context, limit int) ([]Mismatch, error)
}

// Clock lets tests control time.
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
	// AfterFunc runs f in its own goroutine once d has passed (the order TTL cancel). A restart loses it.
	AfterFunc(d time.Duration, f func())
}

// Session is the read-only view core has of the running session.
type Session interface {
	Budget() decimal.Decimal
	PerOrderMax() decimal.Decimal
	MaxOrders() int
	Spent() decimal.Decimal
	// OrdersPlaced is derived from attempts (risk.OrdersPlaced), like Spent.
	OrdersPlaced() int
	KillSwitch() bool
	DryRun() bool
	// ReconciledAt is the last successful reconciliation since connect; the zero time means never.
	// risk.Check blocks buys when it is zero or older than Config.ReconcileMaxAge (Principle II).
	ReconciledAt() time.Time
}
