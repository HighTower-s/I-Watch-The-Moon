package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/adapters/bitkub"
	"moon/internal/adapters/httpapi"
	"moon/internal/config"
	"moon/internal/core/risk"
	"moon/internal/domain"
	"moon/internal/secret"
	"moon/internal/testutil"
)

var now = time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// A real spend recorded in the store must reach risk.Check through the Holder (analyze round 2, C1).
func TestNonZeroSpendReachesRiskCheck(t *testing.T) {
	cfg := config.Config{FeeRate: d("0.0025"), FreshnessLimit: 10 * time.Second, ReconcileMaxAge: time.Hour,
		MaxSpreadPct: d("1"), MinQuoteVolumeTHB: d("1")}
	store := testutil.NewFakeStore()
	var connectedAt time.Time
	spent, placed := sessionFuncs(store, cfg, func() time.Time { return connectedAt })
	h, err := httpapi.NewHolder(spent, placed)
	if err != nil {
		t.Fatal(err)
	}
	connectedAt = now.Add(-time.Hour)
	if err := h.Connect(httpapi.Params{Budget: d("150"), PerOrderMax: d("150"), MaxOrders: 1}, secret.New("k"), secret.New("s"), connectedAt); err != nil {
		t.Fatal(err)
	}
	h.SetReconciledAt(now)

	sym := domain.Symbol{Sym: "btc_thb", MinQuoteSize: d("10"), Tradable: true}
	quote, tk, avail := domain.Quote{Price: d("100"), FetchedAt: now}, domain.Ticker{HighestBid: d("100"), LowestAsk: d("100"), QuoteVolume: d("5"), FetchedAt: now}, d("1000")
	in := risk.Input{Coin: "BTC", Side: domain.Buy, Notional: d("50"), Now: now, Symbol: &sym, Quote: &quote, Ticker: &tk, Available: &avail}
	g := risk.Guard{Session: h, Store: store, Cfg: cfg}

	if rs := g.Check(context.Background(), in); !risk.Passed(rs) {
		t.Fatalf("empty store must pass, failed: %+v", rs)
	}

	// A live open buy of 100 THB: spent = 100.25, so 100.25 + 50 + fee exceeds the 150 budget; and 1 of 1 orders is used.
	_ = store.SaveAttempt(context.Background(), domain.Attempt{ID: "a", Coin: "ETH", Side: domain.Buy, Status: domain.StatusOpen,
		AmountTHB: d("100"), CreatedAt: connectedAt.Add(time.Minute)})
	if got := h.Spent(); !got.Equal(d("100.25")) {
		t.Fatalf("holder spent = %s", got)
	}
	if h.OrdersPlaced() != 1 {
		t.Fatalf("orders placed = %d", h.OrdersPlaced())
	}
	rs := g.Check(context.Background(), in)
	var failed []domain.Check
	for _, r := range rs {
		if !r.Passed {
			failed = append(failed, r.Check)
		}
	}
	if len(failed) != 2 || failed[0] != domain.CheckBudget || failed[1] != domain.CheckMaxOrders {
		t.Fatalf("failed = %v, want budget and max_orders", failed)
	}

	// An attempt from before this session does not count.
	_ = store.SaveAttempt(context.Background(), domain.Attempt{ID: "old", Coin: "ETH", Side: domain.Buy, Status: domain.StatusFilled,
		AmountTHB: d("9999"), CreatedAt: connectedAt.Add(-time.Hour)})
	if got := h.Spent(); !got.Equal(d("100.25")) {
		t.Fatalf("an earlier session leaked into spent: %s", got)
	}
}

func TestStoreErrorFailsClosed(t *testing.T) {
	cfg := config.Config{FeeRate: d("0.0025")}
	store := testutil.NewFakeStore()
	store.Err["Attempts"] = errors.New("disk")
	spent, placed := sessionFuncs(store, cfg, func() time.Time { return time.Time{} })
	if spent().LessThan(d("1000000000")) || placed() < 1000000 {
		t.Fatalf("store error must look like an exhausted budget and order count: %s %d", spent(), placed())
	}
}

// The T029 gate for the order routes: newServer must register them, and an unconnected session must stop a
// preview and a confirm before anything reaches Bitkub.
func TestOrderRoutesAreWiredAndStopWhenNotConnected(t *testing.T) {
	hit := false
	bk := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer bk.Close()
	cfg := config.Config{FeeRate: d("0.0025"), PreviewTTL: 30 * time.Second}
	store := testutil.NewFakeStore()
	spent, placed := sessionFuncs(store, cfg, func() time.Time { return time.Time{} })
	h, err := httpapi.NewHolder(spent, placed)
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(cfg, store, h, bitkub.New(bk.URL, nil), systemClock{})
	if srv.Trader == nil || srv.Symbols == nil || srv.PreviewTTL != cfg.PreviewTTL {
		t.Fatalf("order routes are not wired: %+v", srv)
	}
	for _, p := range []string{"/api/preview", "/api/orders"} {
		w := httptest.NewRecorder()
		srv.Routes().ServeHTTP(w, httptest.NewRequest("POST", p, strings.NewReader(`{"coin":"BTC","side":"buy","amount_thb":"100","preview_id":"x"}`)))
		if w.Code == http.StatusNotFound || w.Code == http.StatusOK {
			t.Fatalf("%s: %d %s", p, w.Code, w.Body)
		}
	}
	if hit {
		t.Fatal("a request reached Bitkub although nothing is connected")
	}
}
