package main

import (
	"context"
	"math"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/adapters/bitkub"
	"moon/internal/adapters/httpapi"
	"moon/internal/config"
	"moon/internal/core/execution"
	"moon/internal/core/positions"
	"moon/internal/core/reconciliation"
	"moon/internal/core/risk"
	"moon/internal/domain"
)

// systemClock is the real domain.Clock.
type systemClock struct{}

// Now implements domain.Clock.
func (systemClock) Now() time.Time { return time.Now() }

// After implements domain.Clock.
func (systemClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// AfterFunc implements domain.Clock.
func (systemClock) AfterFunc(d time.Duration, f func()) { time.AfterFunc(d, f) }

// sessionFuncs wire Session.spent_thb and Session.orders_placed to risk.Spent and risk.OrdersPlaced over the
// Store, counting only attempts made since the session began. On any store error they fail closed: the huge
// spend and order count make the budget and max-orders checks fail (Principle II).
func sessionFuncs(st domain.Store, cfg config.Config, since func() time.Time) (func() decimal.Decimal, func() int) {
	ctx := func() (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.Background(), 5*time.Second)
	}
	spent := func() decimal.Decimal {
		c, cancel := ctx()
		defer cancel()
		v, err := risk.Spent(c, st, cfg.FeeRate, since())
		if err != nil {
			return decimal.New(1, 18)
		}
		return v
	}
	placed := func() int {
		c, cancel := ctx()
		defer cancel()
		n, err := risk.OrdersPlaced(c, st, since())
		if err != nil {
			return math.MaxInt32
		}
		return n
	}
	return spent, placed
}

// newServer wires the order routes: the execution service (guard, sizing, store, exchange) behind the HTTP
// handlers. Order routes exist only because this sets Trader.
func newServer(cfg config.Config, st domain.Store, holder *httpapi.Holder, ex *bitkub.Client, clock domain.Clock) *httpapi.Server {
	svc := &execution.Service{Ex: ex, Store: st, Clock: clock, Session: holder, Cfg: cfg}
	pos := positions.Service{Ex: ex, Store: st, Cancel: svc.Cancel}
	return &httpapi.Server{Holder: holder, Balances: ex, SetCreds: ex.SetCredentials,
		Trader: svc, Symbols: ex, PreviewTTL: cfg.PreviewTTL, Store: st,
		Orders: pos, Abandon: svc, ReconcileEvery: cfg.ReconcileInterval,
		Reconcile: &reconciliation.Reconciler{Ex: ex, Store: st, Clock: clock, Exec: svc, Positions: pos}}
}
