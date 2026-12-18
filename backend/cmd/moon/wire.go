package main

import (
	"context"
	"math"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/config"
	"moon/internal/core/risk"
	"moon/internal/domain"
)

// systemClock is the real domain.Clock.
type systemClock struct{}

func (systemClock) Now() time.Time                         { return time.Now() }
func (systemClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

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
