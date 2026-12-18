package reconciliation

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/config"
	"moon/internal/core/execution"
	"moon/internal/core/positions"
	"moon/internal/core/risk"
	"moon/internal/domain"
	"moon/internal/testutil"
)

var start = time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

type rig struct {
	ex    *testutil.FakeExchange
	store *testutil.FakeStore
	clk   *testutil.FakeClock
	rec   *Reconciler
}

func newRig(t *testing.T, atts ...domain.Attempt) *rig {
	t.Helper()
	r := &rig{ex: testutil.NewFakeExchange(), store: testutil.NewFakeStore(), clk: testutil.NewFakeClock(start)}
	r.ex.OpenByCoin = map[string][]domain.ExchangeOrder{}
	for _, a := range atts {
		if err := r.store.SaveAttempt(context.Background(), a); err != nil {
			t.Fatal(err)
		}
	}
	exec := &execution.Service{Ex: r.ex, Store: r.store, Clock: r.clk, Session: &testutil.FakeSession{}, Cfg: config.Config{FeeRate: d("0.0025")}}
	r.rec = &Reconciler{Ex: r.ex, Store: r.store, Clock: r.clk, Exec: exec,
		Positions: positions.Service{Ex: r.ex, Store: r.store}}
	return r
}

func buy(id string, st domain.Status, bitkubID string, at time.Time) domain.Attempt {
	return domain.Attempt{ID: id, CreatedAt: at, UpdatedAt: at, Coin: "BTC", Side: domain.Buy, AmountTHB: d("100"), Price: d("100"),
		Status: st, BitkubOrderID: bitkubID}
}

func (r *rig) run(t *testing.T) {
	t.Helper()
	if err := r.rec.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) kinds() []domain.MismatchKind {
	var ks []domain.MismatchKind
	for _, m := range r.store.Mismatches {
		ks = append(ks, m.Kind)
	}
	return ks
}

func (r *rig) status(t *testing.T, id string) domain.Status {
	t.Helper()
	for _, a := range r.store.AttemptList {
		if a.ID == id {
			return a.Status
		}
	}
	t.Fatalf("no attempt %s", id)
	return ""
}

func TestStatusDiffersBitkubWinsAndFillsAreRecorded(t *testing.T) {
	r := newRig(t, buy("a1", domain.StatusOpen, "777", start.Add(-time.Hour)))
	r.ex.Info = domain.ExchangeOrder{ID: "777", Side: domain.Buy, Rate: d("100"), Amount: d("100"), Filled: d("100"), Fee: d("0.25"), Status: domain.StatusFilled}
	r.run(t)
	if r.status(t, "a1") != domain.StatusFilled {
		t.Fatal("Bitkub's status did not win")
	}
	if ks := r.kinds(); len(ks) != 1 || ks[0] != domain.MismatchStatusDiffers || r.store.Mismatches[0].AttemptID != "a1" {
		t.Fatalf("mismatches = %+v", r.store.Mismatches)
	}
	if f := r.store.FillList; len(f) != 1 || !f[0].Quantity.Equal(d("1")) {
		t.Fatalf("fills = %+v", f)
	}
	r.run(t) // a second run with nothing new records nothing more
	if len(r.store.Mismatches) != 1 || len(r.store.FillList) != 1 {
		t.Fatalf("repeated run duplicated records: %d mismatches, %d fills", len(r.store.Mismatches), len(r.store.FillList))
	}
}

func TestUnknownAttemptIsResolvedWhenFound(t *testing.T) {
	r := newRig(t, buy("a1", domain.StatusUnknown, "", start.Add(-time.Hour)))
	r.ex.OpenByCoin["BTC"] = []domain.ExchangeOrder{{ID: "555", ClientID: "a1", Coin: "BTC", Side: domain.Buy, Status: domain.StatusOpen}}
	r.ex.Info = domain.ExchangeOrder{ID: "555", Side: domain.Buy, Status: domain.StatusOpen}
	r.run(t)
	if r.status(t, "a1") != domain.StatusOpen {
		t.Fatal("unknown attempt not resolved")
	}
	if a := r.store.AttemptList[0]; a.BitkubOrderID != "555" {
		t.Fatalf("Bitkub ID not stored: %+v", a)
	}
	if ks := r.kinds(); len(ks) != 1 || ks[0] != domain.MismatchStatusDiffers {
		t.Fatalf("kinds = %v (the order is ours, so not unknown_on_bitkub)", ks)
	}
}

func TestUnknownAttemptNotFoundStaysUnknown(t *testing.T) {
	r := newRig(t, buy("a1", domain.StatusUnknown, "", start.Add(-time.Hour)))
	r.run(t)
	if r.status(t, "a1") != domain.StatusUnknown || len(r.store.Mismatches) != 0 || r.ex.Placed != nil {
		t.Fatalf("status %s, mismatches %v", r.status(t, "a1"), r.store.Mismatches)
	}
}

func TestStaleSubmittingNotOnBitkubIsMissing(t *testing.T) {
	r := newRig(t, buy("old", domain.StatusSubmitting, "", start.Add(-time.Hour)), buy("new", domain.StatusSubmitting, "", start.Add(-time.Second)))
	r.run(t)
	if r.status(t, "old") != domain.StatusUnknown || r.status(t, "new") != domain.StatusSubmitting {
		t.Fatalf("old %s new %s", r.status(t, "old"), r.status(t, "new"))
	}
	if ks := r.kinds(); len(ks) != 1 || ks[0] != domain.MismatchMissingOnBitkub {
		t.Fatalf("kinds = %v", ks)
	}
}

func TestStrangerOrderOnTheCoinSetIsReportedOnce(t *testing.T) {
	r := newRig(t, buy("a1", domain.StatusOpen, "777", start.Add(-time.Hour)))
	r.ex.Info = domain.ExchangeOrder{ID: "777", Side: domain.Buy, Status: domain.StatusOpen}
	r.ex.BalanceList = []domain.Balance{{Currency: "ETH", Total: d("1")}, {Currency: "XRP", Total: d("0")}}
	r.ex.OpenByCoin["BTC"] = []domain.ExchangeOrder{{ID: "777", Coin: "BTC", Side: domain.Buy}, {ID: "888", Coin: "BTC", Side: domain.Sell}}
	r.ex.OpenByCoin["ETH"] = []domain.ExchangeOrder{{ID: "999", Coin: "ETH", Side: domain.Sell}}
	r.run(t)
	r.run(t)
	if ks := r.kinds(); len(ks) != 2 || ks[0] != domain.MismatchUnknownOnBitkub || ks[1] != domain.MismatchUnknownOnBitkub {
		t.Fatalf("kinds = %v", ks)
	}
	for _, c := range r.ex.OpenCoins {
		if c == "XRP" {
			t.Fatal("zero-balance coin queried: outside the coin set (FR-014)")
		}
	}
}

func TestOrderAppearingAfterAbandonWinsAndCountsAgain(t *testing.T) {
	r := newRig(t, buy("a1", domain.StatusAbandoned, "", start.Add(-time.Hour)))
	ctx := context.Background()
	if s, _ := risk.Spent(ctx, r.store, d("0.0025"), time.Time{}); !s.IsZero() {
		t.Fatalf("abandoned counted: %s", s)
	}
	r.ex.HistoryList = []domain.ExchangeOrder{{ID: "556", ClientID: "a1", Side: domain.Buy}}
	r.ex.Info = domain.ExchangeOrder{ID: "556", Side: domain.Buy, Rate: d("100"), Amount: d("100"), Filled: d("100"), Status: domain.StatusFilled}
	r.run(t)
	if r.status(t, "a1") != domain.StatusFilled {
		t.Fatal("Bitkub did not win over abandoned")
	}
	if ks := r.kinds(); len(ks) != 1 || ks[0] != domain.MismatchAppearedAfterAbandon {
		t.Fatalf("kinds = %v", ks)
	}
	if s, _ := risk.Spent(ctx, r.store, d("0.0025"), time.Time{}); !s.Equal(d("100.25")) {
		t.Fatalf("spent after it appeared = %s", s)
	}
}

// The runner resets reconciled_at on this error (httpapi TestReconcileRunner...).
func TestAnyLookupErrorFailsTheRun(t *testing.T) {
	r := newRig(t, buy("a1", domain.StatusOpen, "777", start.Add(-time.Hour)))
	r.ex.Err["OrderInfo"] = errors.New("down")
	if err := r.rec.Run(context.Background()); err == nil {
		t.Fatal("want error")
	}
	if r.status(t, "a1") != domain.StatusOpen {
		t.Fatal("a failed run changed the attempt")
	}
}

func TestDryRunAttemptsAreNotReconciled(t *testing.T) {
	a := buy("a1", domain.StatusOpen, "", start.Add(-time.Hour))
	a.DryRun = true
	r := newRig(t, a)
	r.run(t)
	for _, c := range r.ex.Calls {
		if c == "OrderInfo" || c == "History" {
			t.Fatalf("dry-run attempt looked up on Bitkub: %v", r.ex.Calls)
		}
	}
	if r.status(t, "a1") != domain.StatusOpen || len(r.store.Mismatches) != 0 {
		t.Fatal("dry-run attempt changed")
	}
}

// A run older than reconcile_max_age blocks buys; exactly at the limit still passes.
func TestReconcileAgeCutoff(t *testing.T) {
	cfg := config.Config{ReconcileMaxAge: 10 * time.Minute}
	check := func(age time.Duration) bool {
		sess := &testutil.FakeSession{Reconciled: start.Add(-age)}
		g := risk.Guard{Session: sess, Store: testutil.NewFakeStore(), Cfg: cfg}
		for _, x := range g.Check(context.Background(), risk.Input{Coin: "BTC", Side: domain.Buy, Now: start}) {
			if x.Check == domain.CheckReconciled {
				return x.Passed
			}
		}
		t.Fatal("no reconciled check")
		return false
	}
	if !check(10 * time.Minute) {
		t.Fatal("exactly at the limit must pass")
	}
	if check(10*time.Minute + time.Nanosecond) {
		t.Fatal("past the limit must block buys")
	}
}
