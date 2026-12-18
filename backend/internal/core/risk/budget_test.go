package risk

import (
	"context"
	"errors"
	"testing"
	"time"

	"moon/internal/domain"
	"moon/internal/testutil"
)

var fee = d("0.0025")

type fill struct{ qty, price string }

// seed saves an attempt and its fills.
func seed(t *testing.T, s *testutil.FakeStore, id string, side domain.Side, st domain.Status, thb string, dry bool, at time.Time, fills ...fill) {
	t.Helper()
	ctx := context.Background()
	if err := s.SaveAttempt(ctx, domain.Attempt{ID: id, Coin: "BTC", Side: side, Status: st, AmountTHB: d(thb), DryRun: dry, CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
	for i, f := range fills {
		if err := s.SaveFill(ctx, domain.Fill{ID: id + string(rune('a'+i)), AttemptID: id, Quantity: d(f.qty), Price: d(f.price)}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSpentRules(t *testing.T) {
	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		status domain.Status
		thb    string
		fills  []fill
		want   string
	}{
		// Canonical rule (data-model.md): filled value + fee on it + remainder + estimated fee on the remainder.
		{"submitting counts in full plus fee", domain.StatusSubmitting, "100", nil, "100.25"},
		{"open counts in full plus fee", domain.StatusOpen, "100", nil, "100.25"},
		{"unknown counts in full plus fee", domain.StatusUnknown, "100", nil, "100.25"},
		{"partially filled keeps the remainder reserved", domain.StatusPartiallyFilled, "100", []fill{{"0.4", "100"}}, "100.25"},
		{"cancel after partial fill leaves only the filled part", domain.StatusCancelled, "100", []fill{{"0.4", "100"}}, "40.1"},
		{"cancel without fills releases everything", domain.StatusCancelled, "100", nil, "0"},
		{"filled counts the filled value plus fee", domain.StatusFilled, "100", []fill{{"0.5", "100"}, {"0.4", "99.5"}}, "90.0245"},
		{"filled with no recorded fill counts in full (fail closed)", domain.StatusFilled, "100", nil, "100.25"},
		{"abandoned counts zero", domain.StatusAbandoned, "100", nil, "0"},
		{"rejected counts zero", domain.StatusRejected, "100", nil, "0"},
		{"failed counts zero", domain.StatusFailed, "100", nil, "0"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := testutil.NewFakeStore()
			seed(t, s, "a", domain.Buy, tc.status, tc.thb, false, t0, tc.fills...)
			got, err := Spent(context.Background(), s, fee, time.Time{})
			if err != nil || !got.Equal(d(tc.want)) {
				t.Fatalf("spent = %s (%v), want %s", got, err, tc.want)
			}
		})
	}
}

func TestSpentIgnoresSellsDryRunsAndOldSessions(t *testing.T) {
	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	s := testutil.NewFakeStore()
	seed(t, s, "sell", domain.Sell, domain.StatusOpen, "0", false, t0)
	seed(t, s, "dry", domain.Buy, domain.StatusOpen, "500", true, t0)
	seed(t, s, "old", domain.Buy, domain.StatusFilled, "500", false, t0.Add(-time.Hour), fill{"5", "100"})
	seed(t, s, "now", domain.Buy, domain.StatusOpen, "100", false, t0)
	got, err := Spent(context.Background(), s, fee, t0) // the session began at t0
	if err != nil || !got.Equal(d("100.25")) {
		t.Fatalf("spent = %s (%v)", got, err)
	}
}

func TestSpentSumsAttempts(t *testing.T) {
	s := testutil.NewFakeStore()
	seed(t, s, "a", domain.Buy, domain.StatusOpen, "100", false, time.Time{})
	seed(t, s, "b", domain.Buy, domain.StatusCancelled, "100", false, time.Time{}, fill{"0.4", "100"})
	got, _ := Spent(context.Background(), s, fee, time.Time{})
	if !got.Equal(d("140.35")) {
		t.Fatalf("spent = %s", got)
	}
}

func TestSpentStoreErrors(t *testing.T) {
	for _, m := range []string{"Attempts", "Fills"} {
		s := testutil.NewFakeStore()
		seed(t, s, "a", domain.Buy, domain.StatusFilled, "100", false, time.Time{}, fill{"1", "100"})
		s.Err[m] = errors.New("disk")
		if _, err := Spent(context.Background(), s, fee, time.Time{}); err == nil {
			t.Errorf("%s error was swallowed", m)
		}
	}
}

func TestOrdersPlaced(t *testing.T) {
	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	s := testutil.NewFakeStore()
	n := 0
	for _, st := range []domain.Status{domain.StatusSubmitting, domain.StatusOpen, domain.StatusPartiallyFilled, domain.StatusFilled, domain.StatusCancelled, domain.StatusUnknown} {
		n++
		side := domain.Buy
		if n%2 == 0 {
			side = domain.Sell // sells count too
		}
		seed(t, s, string(st), side, st, "10", false, t0)
	}
	for _, st := range []domain.Status{domain.StatusRejected, domain.StatusFailed, domain.StatusAbandoned} {
		seed(t, s, "x"+string(st), domain.Buy, st, "10", false, t0)
	}
	seed(t, s, "dry", domain.Buy, domain.StatusOpen, "10", true, t0)
	seed(t, s, "old", domain.Buy, domain.StatusOpen, "10", false, t0.Add(-time.Hour))
	got, err := OrdersPlaced(context.Background(), s, t0)
	if err != nil || got != 6 {
		t.Fatalf("orders placed = %d (%v), want 6", got, err)
	}
	s.Err["Attempts"] = errors.New("disk")
	if _, err := OrdersPlaced(context.Background(), s, t0); err == nil {
		t.Fatal("store error swallowed")
	}
}
