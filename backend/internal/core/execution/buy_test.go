package execution

import (
	"context"
	"errors"
	"testing"
	"time"

	"moon/internal/domain"
)

func TestPreviewFetchesFreshAskAndStoresNothing(t *testing.T) {
	e := newEnv(t)
	p, err := e.svc.Preview(context.Background(), Request{Coin: "BTC", AmountTHB: d("100")})
	if err != nil {
		t.Fatal(err)
	}
	if !p.Price.Equal(d("100")) || !p.AmountTHB.Equal(d("100")) || !p.EstCoin.Equal(d("1")) || !p.EstFeeTHB.Equal(d("0.25")) || !p.FetchedAt.Equal(start) {
		t.Fatalf("preview = %+v", p)
	}
	if len(p.Risk) == 0 {
		t.Fatal("preview must show the guard results")
	}
	if e.calls("BestAsk") != 1 || e.calls("PlaceLimit") != 0 || len(e.store.AttemptList) != 0 || len(e.store.Risk) != 0 {
		t.Fatalf("calls %v, attempts %d, risk %d: a preview stores nothing and sends nothing", e.ex.Calls, len(e.store.AttemptList), len(e.store.Risk))
	}
}

func TestPreviewShowsFailuresAndRefusesUnderKillSwitch(t *testing.T) {
	e := newEnv(t)
	e.sess.BudgetV = d("50")
	p, err := e.svc.Preview(context.Background(), Request{Coin: "BTC", AmountTHB: d("100")})
	if err != nil || len(p.Risk) == 0 {
		t.Fatalf("%+v %v", p, err)
	}
	failed := false
	for _, r := range p.Risk {
		failed = failed || (!r.Passed && r.Check == domain.CheckBudget)
	}
	if !failed {
		t.Fatalf("budget failure not shown: %+v", p.Risk)
	}
	e.sess.Kill = true
	if _, err := e.svc.Preview(context.Background(), Request{Coin: "BTC", AmountTHB: d("100")}); !errors.Is(err, ErrKillSwitchOn) {
		t.Fatalf("err = %v, want ErrKillSwitchOn", err)
	}
}

func TestPlaceLive(t *testing.T) {
	e := newEnv(t)
	r := e.place()
	if r.Status != domain.StatusOpen || r.BitkubOrderID != "777" || r.AttemptID != "attempt-1" {
		t.Fatalf("result = %+v", r)
	}
	a := e.attempt(r.AttemptID)
	if a.Status != domain.StatusOpen || a.BitkubOrderID != "777" || a.DryRun || a.Side != domain.Buy || a.Coin != "BTC" ||
		!a.AmountTHB.Equal(d("100")) || !a.Price.Equal(d("100")) {
		t.Fatalf("attempt = %+v", a)
	}
	if len(e.ex.Placed) != 1 {
		t.Fatalf("placed %d orders", len(e.ex.Placed))
	}
	p := e.ex.Placed[0]
	if p.ClientID != a.ID || p.Coin != "BTC" || p.Side != domain.Buy || !p.Amount.Equal(d("100")) || !p.Rate.Equal(d("100")) {
		t.Fatalf("request = %+v", p)
	}
	if rs := e.store.Risk[a.ID]; len(rs) < 10 {
		t.Fatalf("guard results not recorded: %d", len(rs))
	}
	e.clk.Advance(0)
	e.svc.Wait()
}

func TestPlaceRevalidatesPrice(t *testing.T) {
	e := newEnv(t)
	r, err := e.svc.Place(context.Background(), Request{Coin: "BTC", AmountTHB: d("100")}, d("99.99")) // ask rose from the preview
	if err != nil || r.Status != domain.StatusRejected || r.Reason != "price_moved" {
		t.Fatalf("%+v %v", r, err)
	}
	if e.calls("PlaceLimit") != 0 || e.calls("BestAsk") != 1 {
		t.Fatalf("calls %v", e.ex.Calls)
	}
	if a := e.attempt(r.AttemptID); a.Status != domain.StatusRejected || a.RejectReason != "price_moved" || a.BitkubOrderID != "" {
		t.Fatalf("attempt = %+v", a)
	}
	// A falling ask is fine: the buy gets the better price.
	e = newEnv(t)
	e.ex.Ask.Price = d("99")
	e.ex.TickerValue.LowestAsk, e.ex.TickerValue.HighestBid = d("99"), d("98.9")
	if r, _ := e.svc.Place(context.Background(), Request{Coin: "BTC", AmountTHB: d("100")}, d("100")); r.Status != domain.StatusOpen {
		t.Fatalf("a lower ask must pass: %+v", r)
	}
}

func TestDoubleConfirmCreatesOneOrder(t *testing.T) {
	e := newEnv(t)
	first := e.place()
	second := e.place() // the first is still open: duplicate in-flight
	if first.Status != domain.StatusOpen || second.Status != domain.StatusRejected || second.Reason != "duplicate_inflight" {
		t.Fatalf("first %+v second %+v", first, second)
	}
	if len(e.ex.Placed) != 1 {
		t.Fatalf("placed %d orders, want 1", len(e.ex.Placed))
	}
}

func TestGuardRejectionSendsNothingAndIsRecorded(t *testing.T) {
	cases := map[string]func(*env){
		"kill_switch":      func(e *env) { e.sess.Kill = true },
		"budget":           func(e *env) { e.sess.BudgetV = d("100") },
		"balance":          func(e *env) { e.ex.BalanceList[0].Available = d("50") },
		"tradable":         func(e *env) { e.ex.SymbolList[0].Tradable = false },
		"fresh_data":       func(e *env) { e.ex.Ask.FetchedAt = start.Add(-time.Minute) },
		"liquidity_spread": func(e *env) { e.ex.TickerValue.HighestBid = d("90") },
		"reconciled":       func(e *env) { e.sess.Reconciled = time.Time{} },
	}
	for want, mut := range cases {
		t.Run(want, func(t *testing.T) {
			e := newEnv(t)
			mut(e)
			r := e.place()
			if r.Status != domain.StatusRejected || r.Reason != want || e.calls("PlaceLimit") != 0 {
				t.Fatalf("result %+v calls %v", r, e.ex.Calls)
			}
			a := e.attempt(r.AttemptID)
			if a.Status != domain.StatusRejected || a.RejectReason != want || a.BitkubOrderID != "" {
				t.Fatalf("attempt = %+v", a)
			}
			if len(e.store.Risk[a.ID]) == 0 {
				t.Fatal("a rejection must keep its guard results (FR-013)")
			}
		})
	}
}

func TestDataErrorsBlockTheBuy(t *testing.T) {
	for name, set := range map[string]func(*env){
		"ticker":   func(e *env) { e.ex.Err["Ticker"] = errors.New("down") },
		"ask":      func(e *env) { e.ex.Err["BestAsk"] = errors.New("down") },
		"balances": func(e *env) { e.ex.Err["Balances"] = errors.New("down") },
		"symbols":  func(e *env) { e.ex.Err["Symbols"] = errors.New("down") },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			set(e)
			r := e.place()
			if r.Status != domain.StatusRejected || r.Reason != "data_error" || e.calls("PlaceLimit") != 0 {
				t.Fatalf("result %+v calls %v", r, e.ex.Calls)
			}
		})
	}
}

func TestBelowMinimumIsRejected(t *testing.T) {
	e := newEnv(t)
	r, err := e.svc.Place(context.Background(), Request{Coin: "BTC", AmountTHB: d("9.99")}, d("100"))
	if err != nil || r.Status != domain.StatusRejected || r.Reason != "min_order" || e.calls("PlaceLimit") != 0 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestDryRunSendsNothing(t *testing.T) {
	e := newEnv(t)
	e.sess.Dry = true
	r := e.place()
	a := e.attempt(r.AttemptID)
	if r.Status != domain.StatusSimulated || !a.DryRun || a.Status != domain.StatusSimulated || a.BitkubOrderID != "" {
		t.Fatalf("result %+v attempt %+v", r, a)
	}
	if e.calls("PlaceLimit") != 0 || len(e.store.Risk[a.ID]) == 0 {
		t.Fatalf("calls %v risk %d", e.ex.Calls, len(e.store.Risk[a.ID]))
	}
	// The whole path ran, including the guard: a dry run that the guard rejects is a rejection, not a simulation.
	e = newEnv(t)
	e.sess.Dry, e.sess.Kill = true, true
	if r := e.place(); r.Status != domain.StatusRejected {
		t.Fatalf("%+v", r)
	}
	// And a dry-run attempt does not make the next real one a duplicate.
	e = newEnv(t)
	e.sess.Dry = true
	e.place()
	e.sess.Dry = false
	if r := e.place(); r.Status != domain.StatusOpen {
		t.Fatalf("dry run blocked a real order: %+v", r)
	}
}

func TestBitkubRefusalIsRecordedAsFailed(t *testing.T) {
	e := newEnv(t)
	e.ex.Err["PlaceLimit"] = &domain.ExchangeError{Code: "bitkub_18", Message: "insufficient balance"}
	r := e.place()
	a := e.attempt(r.AttemptID)
	if r.Status != domain.StatusFailed || r.Reason != "bitkub_18" || a.Status != domain.StatusFailed || a.RejectReason != "bitkub_18" {
		t.Fatalf("result %+v attempt %+v", r, a)
	}
	if e.calls("PlaceLimit") != 1 {
		t.Fatal("a definite refusal must not be retried")
	}
}

func TestNotSentErrorsAreFailedNotUncertain(t *testing.T) {
	e := newEnv(t)
	e.ex.Err["PlaceLimit"] = errors.New("servertime: unexpected response") // nothing reached Bitkub
	r := e.place()
	if r.Status != domain.StatusFailed || r.Reason != "data_error" {
		t.Fatalf("%+v", r)
	}
}

func TestSavingTheAttemptFailsSoNothingIsSent(t *testing.T) {
	e := newEnv(t)
	e.store.Err["SaveAttempt"] = errors.New("disk full")
	if _, err := e.svc.Place(context.Background(), Request{Coin: "BTC", AmountTHB: d("100")}, d("100")); err == nil {
		t.Fatal("want error")
	}
	if e.calls("PlaceLimit") != 0 {
		t.Fatal("an order was sent although `submitting` could not be saved (Principle VII)")
	}
}

func TestRecordingGuardResultsFailsSoNothingIsSent(t *testing.T) {
	e := newEnv(t)
	e.store.Err["SaveRiskResults"] = errors.New("disk full")
	if _, err := e.svc.Place(context.Background(), Request{Coin: "BTC", AmountTHB: d("100")}, d("100")); err == nil {
		t.Fatal("want error")
	}
	if e.calls("PlaceLimit") != 0 {
		t.Fatal("an order was sent although its guard results could not be recorded (Principle XIII)")
	}
	if got := e.store.AttemptList[0].Status; got != domain.StatusRejected {
		t.Fatalf("the saved attempt must not stay `submitting`, got %s", got)
	}
}

func TestStoreErrorDuringTheGuardBlocksBuys(t *testing.T) {
	e := newEnv(t)
	e.store.Err["InFlight"] = errors.New("disk")
	r, err := e.svc.Place(context.Background(), Request{Coin: "BTC", AmountTHB: d("100")}, d("100"))
	if err != nil && e.calls("PlaceLimit") != 0 {
		t.Fatal("order sent")
	}
	if err == nil && (r.Status != domain.StatusRejected || e.calls("PlaceLimit") != 0) {
		t.Fatalf("%+v", r)
	}
}
