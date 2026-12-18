package execution

import (
	"context"
	"testing"

	"moon/internal/domain"
)

// Blocking of Preview and Place by the kill switch is covered in buy_test.go; cancels must keep working (FR-012).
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
