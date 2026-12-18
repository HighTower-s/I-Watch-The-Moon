package execution

import (
	"errors"
	"testing"
	"time"

	"moon/internal/domain"
)

func TestNothingIsCancelledBeforeTheTTL(t *testing.T) {
	e := newEnv(t)
	e.place()
	e.clk.Advance(59 * time.Second)
	e.svc.Wait()
	if e.calls("Cancel") != 0 {
		t.Fatalf("cancelled early: %v", e.ex.Calls)
	}
	e.clk.Advance(time.Second)
	e.svc.Wait()
	if e.calls("Cancel") != 1 {
		t.Fatalf("calls %v", e.ex.Calls)
	}
}

func TestTTLCancelsAndConfirmsTheFinalStatus(t *testing.T) {
	e := newEnv(t)
	r := e.place()
	e.ex.Info = domain.ExchangeOrder{ID: "777", Status: domain.StatusCancelled, Rate: d("100"), Amount: d("100")}
	e.clk.Advance(60 * time.Second)
	e.svc.Wait()
	a := e.attempt(r.AttemptID)
	if a.Status != domain.StatusCancelled || e.calls("Cancel") != 1 || e.calls("OrderInfo") != 1 || len(e.store.FillList) != 0 {
		t.Fatalf("attempt %+v calls %v fills %v", a, e.ex.Calls, e.store.FillList)
	}
}

func TestTTLKeepsAPartialFill(t *testing.T) {
	e := newEnv(t)
	r := e.place()
	e.ex.Info = domain.ExchangeOrder{ID: "777", Status: domain.StatusCancelled, Rate: d("100"), Amount: d("100"), Filled: d("40"), Fee: d("0.1")}
	e.clk.Advance(60 * time.Second)
	e.svc.Wait()
	a := e.attempt(r.AttemptID)
	if a.Status != domain.StatusCancelled || len(e.store.FillList) != 1 {
		t.Fatalf("attempt %+v fills %+v", a, e.store.FillList)
	}
	f := e.store.FillList[0]
	if !f.Quantity.Equal(d("0.4")) || !f.Price.Equal(d("100")) || !f.FeeTHB.Equal(d("0.1")) || f.AttemptID != a.ID {
		t.Fatalf("fill = %+v", f)
	}
	// 0.4 x 100 = 40 THB filled, which is what risk.Spent keeps after a cancel.
	if !f.Quantity.Mul(f.Price).Equal(d("40")) {
		t.Fatal("the fill must preserve the filled THB value")
	}
}

func TestTTLWhenItFilledMeanwhile(t *testing.T) {
	e := newEnv(t)
	r := e.place()
	e.ex.Err["Cancel"] = &domain.ExchangeError{Code: "bitkub_21"} // too late: nothing to cancel
	e.ex.Info = domain.ExchangeOrder{ID: "777", Status: domain.StatusFilled, Rate: d("100"), Amount: d("100"), Filled: d("100"), Fee: d("0.25")}
	e.clk.Advance(60 * time.Second)
	e.svc.Wait()
	if a := e.attempt(r.AttemptID); a.Status != domain.StatusFilled || len(e.store.FillList) != 1 {
		t.Fatalf("attempt %+v fills %v", a, e.store.FillList)
	}
}

func TestTTLCancelFailureLeavesItOpenForReconciliation(t *testing.T) {
	e := newEnv(t)
	r := e.place()
	e.ex.Err["Cancel"] = errors.New("network")
	e.ex.Info = domain.ExchangeOrder{ID: "777", Status: domain.StatusOpen, Rate: d("100"), Amount: d("100")}
	e.clk.Advance(60 * time.Second)
	e.svc.Wait()
	if a := e.attempt(r.AttemptID); a.Status != domain.StatusOpen {
		t.Fatalf("a failed cancel must not pretend the order is cancelled: %+v", a)
	}
}

func TestTTLInfoFailureChangesNothing(t *testing.T) {
	e := newEnv(t)
	r := e.place()
	e.ex.Err["OrderInfo"] = errors.New("network")
	e.clk.Advance(60 * time.Second)
	e.svc.Wait()
	if a := e.attempt(r.AttemptID); a.Status != domain.StatusOpen || e.calls("Cancel") != 1 {
		t.Fatalf("attempt %+v calls %v", a, e.ex.Calls)
	}
}

func TestDryRunHasNoTimer(t *testing.T) {
	e := newEnv(t)
	e.sess.Dry = true
	e.place()
	e.clk.Advance(time.Hour)
	e.svc.Wait()
	if e.calls("Cancel") != 0 || e.calls("OrderInfo") != 0 {
		t.Fatalf("dry run touched Bitkub: %v", e.ex.Calls)
	}
}

func TestRejectedOrFailedAttemptsHaveNoTimer(t *testing.T) {
	e := newEnv(t)
	e.ex.Err["PlaceLimit"] = &domain.ExchangeError{Code: "bitkub_18"}
	e.place()
	e.sess.Kill = true
	e.place()
	e.clk.Advance(time.Hour)
	e.svc.Wait()
	if e.calls("Cancel") != 0 {
		t.Fatalf("calls %v", e.ex.Calls)
	}
}
