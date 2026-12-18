package risk

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/config"
	"moon/internal/domain"
	"moon/internal/testutil"
)

var now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// env is a complete, passing buy of 100 THB. Each test changes one thing.
type env struct {
	sess  *testutil.FakeSession
	store *testutil.FakeStore
	cfg   config.Config
	in    Input
}

func newEnv() *env {
	sym := domain.Symbol{Sym: "btc_thb", MinQuoteSize: d("10"), QuantityStep: d("0.00000001"), PriceStep: d("0.01"), Tradable: true}
	quote := domain.Quote{Price: d("100"), FetchedAt: now.Add(-time.Second)}
	// spread (100-99)/100 = 1.0% and volume 1,000,000 sit exactly on the default limits.
	tk := domain.Ticker{Sym: "btc_thb", HighestBid: d("99"), LowestAsk: d("100"), QuoteVolume: d("1000000"), FetchedAt: now.Add(-time.Second)}
	avail := d("500")
	return &env{
		sess:  &testutil.FakeSession{BudgetV: d("1000"), PerOrderMaxV: d("200"), MaxOrdersV: 5, Reconciled: now.Add(-time.Minute)},
		store: testutil.NewFakeStore(),
		cfg: config.Config{FeeRate: d("0.0025"), FreshnessLimit: 10 * time.Second, ReconcileMaxAge: 10 * time.Minute,
			MaxSpreadPct: d("1"), MinQuoteVolumeTHB: d("1000000")},
		in: Input{Coin: "BTC", Side: domain.Buy, Notional: d("100"), Now: now, Symbol: &sym, Quote: &quote, Ticker: &tk, Available: &avail},
	}
}

func (e *env) check() []domain.RiskResult {
	return Guard{Session: e.sess, Store: e.store, Cfg: e.cfg}.Check(context.Background(), e.in)
}

func failed(rs []domain.RiskResult) []domain.Check {
	var out []domain.Check
	for _, r := range rs {
		if !r.Passed {
			out = append(out, r.Check)
		}
	}
	return out
}

func wantOnly(t *testing.T, e *env, want ...domain.Check) {
	t.Helper()
	got := failed(e.check())
	if len(got) != len(want) {
		t.Fatalf("failed checks = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("failed checks = %v, want %v", got, want)
		}
	}
}

func TestBaselinePasses(t *testing.T) {
	e := newEnv()
	rs := e.check()
	if !Passed(rs) || len(failed(rs)) != 0 {
		t.Fatalf("baseline failed: %v", failed(rs))
	}
	seen := map[domain.Check]bool{}
	for _, r := range rs {
		seen[r.Check] = true
		if r.Detail == "" || !r.CreatedAt.Equal(now) {
			t.Errorf("result %s lacks detail or time: %+v", r.Check, r)
		}
	}
	for _, c := range domain.AllChecks {
		if c != domain.CheckDataError && !seen[c] { // data_error is only reported when it happens... see TestDataError
			t.Errorf("buy did not evaluate %s", c)
		}
	}
}

func TestKillSwitch(t *testing.T) {
	e := newEnv()
	e.sess.Kill = true
	wantOnly(t, e, domain.CheckKillSwitch)
	e.in.Side, e.in.Quantity = domain.Sell, d("1") // blocks sells too: it blocks every new order
	e.in.Available = ptr(d("5"))
	wantOnly(t, e, domain.CheckKillSwitch)
}

func ptr(v decimal.Decimal) *decimal.Decimal { return &v }

func TestBudgetBoundary(t *testing.T) {
	for _, tc := range []struct {
		budget string
		pass   bool
	}{
		{"1001.25", true},  // spent 500 + order 500 + fee 1.25 equals the budget
		{"1001.24", false}, // one satang over
		{"1001.26", true},
	} {
		e := newEnv()
		e.sess.PerOrderMaxV, e.sess.SpentV, e.sess.BudgetV = d("1000"), d("500"), d(tc.budget)
		e.in.Notional, e.in.Available = d("500"), ptr(d("10000"))
		if tc.pass {
			wantOnly(t, e)
		} else {
			wantOnly(t, e, domain.CheckBudget)
		}
	}
}

func TestPerOrderMax(t *testing.T) {
	e := newEnv()
	e.in.Notional = d("200")
	wantOnly(t, e) // equal passes
	e.in.Notional = d("200.01")
	wantOnly(t, e, domain.CheckPerOrderMax)
}

func TestMaxOrders(t *testing.T) {
	e := newEnv()
	e.sess.OrdersPlacedV = 4
	wantOnly(t, e) // the fifth order is allowed
	e.sess.OrdersPlacedV = 5
	wantOnly(t, e, domain.CheckMaxOrders)
}

func TestMinOrder(t *testing.T) {
	e := newEnv()
	e.in.Notional = d("10")
	wantOnly(t, e)
	e.in.Notional = d("9.99")
	wantOnly(t, e, domain.CheckMinOrder)
}

func TestBalance(t *testing.T) {
	e := newEnv()
	e.in.Available = ptr(d("100.25")) // order + estimated fee exactly
	wantOnly(t, e)
	e.in.Available = ptr(d("100.24"))
	wantOnly(t, e, domain.CheckBalance)
	e.in.Available = nil // balance unknown
	wantOnly(t, e, domain.CheckBalance)
}

func TestDuplicateInFlight(t *testing.T) {
	live := func(coin string, side domain.Side, st domain.Status, dry bool) domain.Attempt {
		return domain.Attempt{ID: coin + string(side) + string(st), Coin: coin, Side: side, Status: st, DryRun: dry, AmountTHB: d("10")}
	}
	e := newEnv()
	_ = e.store.SaveAttempt(context.Background(), live("BTC", domain.Buy, domain.StatusOpen, false))
	wantOnly(t, e, domain.CheckDuplicateInflight)

	e = newEnv()
	_ = e.store.SaveAttempt(context.Background(), live("BTC", domain.Buy, domain.StatusFilled, false)) // finished
	_ = e.store.SaveAttempt(context.Background(), live("BTC", domain.Sell, domain.StatusOpen, false))  // other side
	_ = e.store.SaveAttempt(context.Background(), live("ETH", domain.Buy, domain.StatusOpen, false))   // other coin
	wantOnly(t, e)
}

func TestFreshData(t *testing.T) {
	e := newEnv()
	e.in.Quote.FetchedAt = now.Add(-10 * time.Second) // exactly the limit
	wantOnly(t, e)
	e.in.Quote.FetchedAt = now.Add(-10*time.Second - time.Millisecond)
	wantOnly(t, e, domain.CheckFreshData)

	e = newEnv()
	e.in.Ticker.FetchedAt = now.Add(-time.Minute)
	wantOnly(t, e, domain.CheckFreshData)

	e = newEnv()
	e.in.Quote.FetchedAt = now.Add(time.Minute) // from the future: inconsistent
	wantOnly(t, e, domain.CheckFreshData)

	e = newEnv()
	e.in.Quote = nil // missing
	wantOnly(t, e, domain.CheckFreshData)
}

func TestTradable(t *testing.T) {
	e := newEnv()
	e.in.Symbol.Tradable = false
	wantOnly(t, e, domain.CheckTradable)
	e = newEnv()
	e.in.Symbol = nil
	got := failed(e.check())
	if len(got) == 0 || got[0] != domain.CheckMinOrder && got[0] != domain.CheckTradable {
		t.Fatalf("a missing symbol must block, got %v", got)
	}
	foundTradable := false
	for _, c := range got {
		foundTradable = foundTradable || c == domain.CheckTradable
	}
	if !foundTradable {
		t.Fatalf("missing symbol must fail tradable, got %v", got)
	}
}

func TestLiquidity(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*domain.Ticker)
		pass bool
		code string
	}{
		{"spread exactly at limit", func(*domain.Ticker) {}, true, ""},
		{"spread just above", func(tk *domain.Ticker) { tk.HighestBid = d("98.99") }, false, "liquidity_spread"},
		{"volume exactly at limit", func(tk *domain.Ticker) { tk.QuoteVolume = d("1000000") }, true, ""},
		{"volume just below", func(tk *domain.Ticker) { tk.QuoteVolume = d("999999.99") }, false, "liquidity_volume"},
		{"crossed book", func(tk *domain.Ticker) { tk.HighestBid = d("101") }, false, "liquidity_spread"},
		{"zero ask", func(tk *domain.Ticker) { tk.LowestAsk = d("0") }, false, "liquidity_spread"},
		{"zero bid", func(tk *domain.Ticker) { tk.HighestBid = d("0") }, false, "liquidity_spread"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv()
			tc.mut(e.in.Ticker)
			rs := e.check()
			if tc.pass {
				if !Passed(rs) {
					t.Fatalf("failed: %v", failed(rs))
				}
				return
			}
			f, ok := FirstFailure(rs)
			if !ok || f.Check != domain.CheckLiquidity || ReasonCode(f) != tc.code {
				t.Fatalf("first failure = %+v (code %q), want liquidity %s", f, ReasonCode(f), tc.code)
			}
		})
	}
	e := newEnv()
	e.in.Ticker = nil
	wantOnly(t, e, domain.CheckFreshData, domain.CheckLiquidity) // no ticker: not fresh, not liquid
}

func TestReconciledAndUnknownBlockBuys(t *testing.T) {
	e := newEnv()
	e.sess.Reconciled = time.Time{} // never reconciled since connect
	wantOnly(t, e, domain.CheckReconciled)

	e = newEnv()
	e.sess.Reconciled = now.Add(-10 * time.Minute) // exactly reconcile_max_age
	wantOnly(t, e)
	e.sess.Reconciled = now.Add(-10*time.Minute - time.Nanosecond)
	wantOnly(t, e, domain.CheckReconciled)

	e = newEnv() // an unknown attempt on ANY coin blocks buys
	_ = e.store.SaveAttempt(context.Background(), domain.Attempt{ID: "u", Coin: "ETH", Side: domain.Sell, Status: domain.StatusUnknown})
	wantOnly(t, e, domain.CheckReconciled)

	e = newEnv() // a dry-run unknown never counts
	_ = e.store.SaveAttempt(context.Background(), domain.Attempt{ID: "u", Coin: "ETH", Side: domain.Sell, Status: domain.StatusUnknown, DryRun: true})
	wantOnly(t, e)
}

func TestDataErrorBlocksBuys(t *testing.T) {
	e := newEnv()
	e.in.DataErr = errors.New("bitkub down")
	wantOnly(t, e, domain.CheckDataError)

	for _, method := range []string{"NonTerminal", "InFlight"} {
		e = newEnv()
		e.store.Err[method] = errors.New("disk")
		got := failed(e.check())
		if len(got) == 0 || got[len(got)-1] != domain.CheckDataError && !contains(got, domain.CheckDataError) {
			t.Fatalf("store error in %s must give data_error, got %v", method, got)
		}
		if f, _ := FirstFailure(e.check()); f.Check == "" {
			t.Fatal("no failure reported")
		}
	}
}

func contains(cs []domain.Check, c domain.Check) bool {
	for _, x := range cs {
		if x == c {
			return true
		}
	}
	return false
}

func TestSellsSkipBuyOnlyChecks(t *testing.T) {
	e := newEnv()
	// Everything buy-only is broken: budget spent, order cap hit, over per-order max, stale ticker, no ticker,
	// never reconciled, an unknown attempt, a data error. A sell must still pass (Principle II: exits may run).
	e.sess.SpentV, e.sess.OrdersPlacedV, e.sess.Reconciled = d("1000"), 5, time.Time{}
	e.in.Side, e.in.Quantity, e.in.Notional = domain.Sell, d("3"), d("300")
	e.in.Available = ptr(d("3"))
	e.in.Ticker = nil
	e.in.DataErr = errors.New("ticker down")
	_ = e.store.SaveAttempt(context.Background(), domain.Attempt{ID: "u", Coin: "ETH", Side: domain.Buy, Status: domain.StatusUnknown})
	rs := e.check()
	if !Passed(rs) {
		t.Fatalf("sell blocked by %v", failed(rs))
	}
	for _, r := range rs {
		switch r.Check {
		case domain.CheckBudget, domain.CheckPerOrderMax, domain.CheckMaxOrders, domain.CheckLiquidity, domain.CheckReconciled, domain.CheckDataError:
			t.Errorf("sell evaluated buy-only check %s", r.Check)
		}
	}
	// A failing store does not stop a sell either.
	e.store.Err["InFlight"] = errors.New("disk")
	if rs := e.check(); !Passed(rs) {
		t.Fatalf("sell blocked by a store error: %v", failed(rs))
	}
	// But a sell still needs balance, minimum size, a tradable coin and fresh price data.
	e.in.Available = ptr(d("2.99"))
	e.in.Quantity = d("3")
	if got := failed(e.check()); len(got) != 1 || got[0] != domain.CheckBalance {
		t.Fatalf("got %v", got)
	}
}

func TestAllChecksEvaluatedFirstFailureDecides(t *testing.T) {
	e := newEnv()
	e.sess.Kill = true
	e.in.Notional = d("5") // also below the minimum
	rs := e.check()
	got := failed(rs)
	if len(got) < 2 || !contains(got, domain.CheckKillSwitch) || !contains(got, domain.CheckMinOrder) {
		t.Fatalf("not all checks evaluated: %v", got)
	}
	if f, ok := FirstFailure(rs); !ok || f.Check != domain.CheckKillSwitch || ReasonCode(f) != "kill_switch" {
		t.Fatalf("first failure = %+v", f)
	}
	if Passed(rs) {
		t.Fatal("Passed must be false")
	}
}

// Dry-run attempts never count toward any check.
func TestDryRunAttemptsNeverCount(t *testing.T) {
	e := newEnv()
	ctx := context.Background()
	for _, st := range []domain.Status{domain.StatusOpen, domain.StatusUnknown, domain.StatusSubmitting, domain.StatusPartiallyFilled} {
		_ = e.store.SaveAttempt(ctx, domain.Attempt{ID: "d" + string(st), Coin: "BTC", Side: domain.Buy, Status: st, DryRun: true, AmountTHB: d("999999")})
	}
	wantOnly(t, e) // no duplicate, no unknown block
	spent, err := Spent(ctx, e.store, e.cfg.FeeRate, time.Time{})
	if err != nil || !spent.IsZero() {
		t.Fatalf("spent = %s, %v", spent, err)
	}
	if n, err := OrdersPlaced(ctx, e.store, time.Time{}); err != nil || n != 0 {
		t.Fatalf("orders placed = %d, %v", n, err)
	}
}
