package execution

import (
	"context"
	"testing"

	"moon/internal/domain"
)

// openAttempt stores attempt-1 as an open buy known to Bitkub as order 777.
func openAttempt(e *env) {
	if r := e.place(); r.Status != domain.StatusOpen {
		e.t.Fatalf("setup: %+v", r)
	}
	e.ex.Calls = nil
}

func TestCancelWorksWhileKillSwitchIsOn(t *testing.T) {
	e := newEnv(t)
	openAttempt(e)
	e.sess.Kill = true
	e.ex.Info = domain.ExchangeOrder{ID: "777", Side: domain.Buy, Rate: d("100"), Amount: d("100"), Filled: d("40"), Fee: d("0.1"), Status: domain.StatusCancelled}
	st, err := e.svc.Cancel(context.Background(), "BTC", domain.Buy, "777")
	if err != nil || st != domain.StatusCancelled || e.calls("Cancel") != 1 {
		t.Fatalf("status %s, err %v, calls %v", st, err, e.ex.Calls)
	}
	if a := e.attempt("attempt-1"); a.Status != domain.StatusCancelled {
		t.Fatalf("local attempt not updated: %+v", a)
	}
	if f := e.store.FillList; len(f) != 1 || !f[0].Quantity.Equal(d("0.4")) {
		t.Fatalf("partial fill kept as a fill: %+v", f)
	}
}

func TestCancelInDryRunNeverCallsBitkub(t *testing.T) {
	e := newEnv(t)
	e.sess.Dry = true
	st, err := e.svc.Cancel(context.Background(), "BTC", domain.Buy, "777")
	if err != nil || st != domain.StatusSimulated || len(e.ex.Calls) != 0 {
		t.Fatalf("status %s, err %v, calls %v", st, err, e.ex.Calls)
	}
}

func TestCancelRefusedReturnsTheBitkubError(t *testing.T) {
	e := newEnv(t)
	e.ex.Err["Cancel"] = &domain.ExchangeError{Code: "bitkub_21"}
	if _, err := e.svc.Cancel(context.Background(), "BTC", domain.Buy, "777"); err == nil || e.calls("OrderInfo") != 0 {
		t.Fatalf("err %v, calls %v", err, e.ex.Calls)
	}
}
