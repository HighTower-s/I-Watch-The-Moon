package execution

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/config"
	"moon/internal/domain"
	"moon/internal/testutil"
)

var start = time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// env is a complete world in which a 100 THB BTC buy at 100 passes every check.
type env struct {
	t     *testing.T
	ex    *testutil.FakeExchange
	store *testutil.FakeStore
	clk   *testutil.FakeClock
	sess  *testutil.FakeSession
	svc   *Service
	n     int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, ex: testutil.NewFakeExchange(), store: testutil.NewFakeStore(), clk: testutil.NewFakeClock(start)}
	e.sess = &testutil.FakeSession{BudgetV: d("1000"), PerOrderMaxV: d("500"), MaxOrdersV: 5, Reconciled: start}
	e.ex.SymbolList = []domain.Symbol{{Sym: "btc_thb", MinQuoteSize: d("10"), PriceStep: d("0.01"), BaseScale: 8, QuoteScale: 2, Tradable: true, FetchedAt: start}}
	e.ex.Ask = domain.Quote{Price: d("100"), FetchedAt: start}
	e.ex.TickerValue = domain.Ticker{Sym: "btc_thb", HighestBid: d("99.5"), LowestAsk: d("100"), QuoteVolume: d("2000000"), FetchedAt: start}
	e.ex.BalanceList = []domain.Balance{{Currency: "THB", Available: d("1000"), Total: d("1000")}}
	e.ex.PlaceResult = domain.Placed{OrderID: "777", Fee: d("0.25")}
	cfg := config.Config{FeeRate: d("0.0025"), FreshnessLimit: 10 * time.Second, OrderTTL: 60 * time.Second,
		ReconcileMaxAge: 10 * time.Minute, MaxSpreadPct: d("1"), MinQuoteVolumeTHB: d("1000000")}
	e.svc = &Service{Ex: e.ex, Store: e.store, Clock: e.clk, Session: e.sess, Cfg: cfg,
		NewID: func() string { e.n++; return "attempt-" + string(rune('0'+e.n)) }}
	return e
}

func (e *env) place() Result {
	e.t.Helper()
	r, err := e.svc.Place(context.Background(), Request{Coin: "BTC", AmountTHB: d("100")}, d("100"))
	if err != nil {
		e.t.Fatalf("Place: %v", err)
	}
	return r
}

func (e *env) calls(name string) int {
	n := 0
	for _, c := range e.ex.Calls {
		if c == name {
			n++
		}
	}
	return n
}

func (e *env) attempt(id string) domain.Attempt {
	e.t.Helper()
	for _, a := range e.store.AttemptList {
		if a.ID == id {
			return a
		}
	}
	e.t.Fatalf("attempt %s not stored", id)
	return domain.Attempt{}
}
