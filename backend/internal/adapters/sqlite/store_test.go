package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
	"moon/internal/testutil"
)

var t0 = time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

func newStore(t *testing.T) (*Store, *testutil.FakeClock) {
	t.Helper()
	clk := testutil.NewFakeClock(t0)
	s, err := Open(filepath.Join(t.TempDir(), "moon.db"), clk)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, clk
}

func attempt(id, coin string, side domain.Side, st domain.Status, dry bool, at time.Time) domain.Attempt {
	return domain.Attempt{
		ID: id, CreatedAt: at, Coin: coin, Side: side, AmountTHB: decimal.RequireFromString("100.50"),
		AmountCoin: decimal.Zero, Price: decimal.RequireFromString("1234567.01"), DryRun: dry, Status: st, UpdatedAt: at,
	}
}

func TestRoundTripKeepsDecimalsAndTimes(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	in := attempt("a1", "BTC", domain.Buy, domain.StatusSubmitting, false, t0.Add(123456789*time.Nanosecond))
	if err := s.SaveAttempt(ctx, in); err != nil {
		t.Fatal(err)
	}
	got, err := s.Attempts(ctx, 10, time.Time{})
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	g := got[0]
	if !g.AmountTHB.Equal(in.AmountTHB) || !g.Price.Equal(in.Price) || !g.CreatedAt.Equal(in.CreatedAt) ||
		g.Status != in.Status || g.DryRun || g.BitkubOrderID != "" {
		t.Fatalf("round trip differs: %+v vs %+v", g, in)
	}
}

func TestAttemptsNewestFirstWithBeforeAndLimit(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	for i, id := range []string{"a", "b", "c"} {
		if err := s.SaveAttempt(ctx, attempt(id, "BTC", domain.Buy, domain.StatusFilled, false, t0.Add(time.Duration(i)*time.Minute))); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := s.Attempts(ctx, 2, time.Time{})
	if len(got) != 2 || got[0].ID != "c" || got[1].ID != "b" {
		t.Fatalf("order/limit wrong: %+v", got)
	}
	got, _ = s.Attempts(ctx, 10, t0.Add(time.Minute)) // strictly before b
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("before wrong: %+v", got)
	}
}

func TestUpdateAttempt(t *testing.T) {
	s, clk := newStore(t)
	ctx := context.Background()
	_ = s.SaveAttempt(ctx, attempt("a", "BTC", domain.Buy, domain.StatusSubmitting, false, t0))
	clk.Advance(time.Minute)
	if err := s.UpdateAttempt(ctx, "a", domain.StatusOpen, "77", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateAttempt(ctx, "a", domain.StatusFailed, "", "bitkub_18"); err != nil { // empty id keeps "77", reason is stored
		t.Fatal(err)
	}
	g, _ := s.Attempts(ctx, 1, time.Time{})
	if g[0].Status != domain.StatusFailed || g[0].RejectReason != "bitkub_18" || g[0].BitkubOrderID != "77" || !g[0].UpdatedAt.Equal(t0.Add(time.Minute)) {
		t.Fatalf("update wrong: %+v", g[0])
	}
	if err := s.UpdateAttempt(ctx, "nope", domain.StatusOpen, "", ""); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestInFlight(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	check := func(coin string, side domain.Side, want bool, why string) {
		t.Helper()
		if got, err := s.InFlight(ctx, coin, side); err != nil || got != want {
			t.Fatalf("%s: got %v, %v want %v", why, got, err, want)
		}
	}
	check("BTC", domain.Buy, false, "empty")
	_ = s.SaveAttempt(ctx, attempt("d", "BTC", domain.Buy, domain.StatusOpen, true, t0))
	check("BTC", domain.Buy, false, "dry run never counts")
	_ = s.SaveAttempt(ctx, attempt("f", "BTC", domain.Buy, domain.StatusFilled, false, t0))
	check("BTC", domain.Buy, false, "terminal")
	_ = s.SaveAttempt(ctx, attempt("u", "BTC", domain.Buy, domain.StatusUnknown, false, t0))
	check("BTC", domain.Buy, true, "unknown is in flight")
	check("BTC", domain.Sell, false, "other side")
	check("ETH", domain.Buy, false, "other coin")
}

func TestNonTerminalIsOldestFirstAndIncludesDryRunFlag(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	_ = s.SaveAttempt(ctx, attempt("late", "ETH", domain.Buy, domain.StatusOpen, false, t0.Add(time.Minute)))
	_ = s.SaveAttempt(ctx, attempt("early", "BTC", domain.Sell, domain.StatusUnknown, false, t0))
	_ = s.SaveAttempt(ctx, attempt("done", "BTC", domain.Buy, domain.StatusFilled, false, t0))
	_ = s.SaveAttempt(ctx, attempt("gone", "BTC", domain.Buy, domain.StatusAbandoned, false, t0))
	_ = s.SaveAttempt(ctx, attempt("part", "BTC", domain.Buy, domain.StatusPartiallyFilled, false, t0.Add(2*time.Minute)))
	got, err := s.NonTerminal(ctx)
	if err != nil || len(got) != 3 || got[0].ID != "early" || got[1].ID != "late" || got[2].ID != "part" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestFillsRoundTripOldestFirstPerAttempt(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	_ = s.SaveAttempt(ctx, attempt("a", "BTC", domain.Buy, domain.StatusPartiallyFilled, false, t0))
	_ = s.SaveAttempt(ctx, attempt("b", "BTC", domain.Buy, domain.StatusFilled, false, t0))
	mk := func(id, att, q string, at time.Time) domain.Fill {
		return domain.Fill{ID: id, AttemptID: att, Quantity: decimal.RequireFromString(q), Price: decimal.RequireFromString("1500000.25"),
			FeeTHB: decimal.RequireFromString("0.37"), FilledAt: at}
	}
	for _, f := range []domain.Fill{mk("f2", "a", "0.002", t0.Add(time.Second)), mk("f1", "a", "0.001", t0), mk("f3", "b", "5", t0)} {
		if err := s.SaveFill(ctx, f); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Fills(ctx, "a")
	if err != nil || len(got) != 2 || got[0].ID != "f1" || got[1].ID != "f2" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if !got[0].Quantity.Equal(decimal.RequireFromString("0.001")) || !got[0].Price.Equal(decimal.RequireFromString("1500000.25")) ||
		!got[0].FeeTHB.Equal(decimal.RequireFromString("0.37")) || !got[0].FilledAt.Equal(t0) {
		t.Fatalf("fill differs: %+v", got[0])
	}
	if none, err := s.Fills(ctx, "nope"); err != nil || len(none) != 0 {
		t.Fatalf("unknown attempt: %v %v", none, err)
	}
}

func TestRiskFillsMismatchesAreStored(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	_ = s.SaveAttempt(ctx, attempt("a", "BTC", domain.Buy, domain.StatusOpen, false, t0))
	if err := s.SaveRiskResults(ctx, "a", []domain.RiskResult{
		{Check: domain.CheckBudget, Passed: true, Detail: "ok", CreatedAt: t0},
		{Check: domain.CheckLiquidity, Passed: false, Detail: "spread", CreatedAt: t0},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFill(ctx, domain.Fill{ID: "f1", AttemptID: "a", Quantity: decimal.RequireFromString("0.001"),
		Price: decimal.NewFromInt(1), FeeTHB: decimal.Zero, FilledAt: t0}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveMismatch(ctx, domain.Mismatch{ID: "m1", DetectedAt: t0, AttemptID: "a",
		Kind: domain.MismatchStatusDiffers, LocalValue: "open", BitkubValue: "cancelled", Resolution: "local set to cancelled"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveMismatch(ctx, domain.Mismatch{ID: "m2", DetectedAt: t0, Kind: domain.MismatchUnknownOnBitkub}); err != nil {
		t.Fatalf("mismatch without attempt: %v", err)
	}
	rs, err := s.RiskResults(ctx, "a")
	if err != nil || len(rs) != 2 || rs[0].Check != domain.CheckBudget || !rs[0].Passed || rs[1].Passed || rs[1].Detail != "spread" || !rs[1].CreatedAt.Equal(t0) {
		t.Fatalf("risk results = %+v, err %v", rs, err)
	}
	ms, err := s.ListMismatches(ctx, 0)
	if err != nil || len(ms) != 2 || ms[0].ID != "m2" || ms[1].AttemptID != "a" || ms[1].Resolution != "local set to cancelled" {
		t.Fatalf("mismatches = %+v, err %v", ms, err)
	}
	if ms, _ := s.ListMismatches(ctx, 1); len(ms) != 1 {
		t.Fatalf("limit ignored: %d", len(ms))
	}
	// A risk result for a missing attempt is refused (foreign key), so history cannot dangle.
	if err := s.SaveRiskResults(ctx, "ghost", []domain.RiskResult{{Check: domain.CheckBudget, CreatedAt: t0}}); err == nil {
		t.Fatal("want foreign key error")
	}
}
