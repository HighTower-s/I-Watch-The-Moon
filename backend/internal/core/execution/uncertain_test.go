package execution

import (
	"context"
	"errors"
	"testing"
	"time"

	"moon/internal/domain"
)

func uncertain(e *env) {
	e.ex.Err["PlaceLimit"] = errors.Join(domain.ErrUncertain, errors.New("timeout"))
}

func TestUncertainThenFoundOpen(t *testing.T) {
	e := newEnv(t)
	uncertain(e)
	// The order exists on Bitkub, matched by our client ID.
	e.ex.Open = []domain.ExchangeOrder{{ID: "555", ClientID: "attempt-1", Side: domain.Buy, Rate: d("100"), Amount: d("100"), Status: domain.StatusOpen}}
	r := e.place()
	a := e.attempt(r.AttemptID)
	if r.Status != domain.StatusOpen || a.Status != domain.StatusOpen || a.BitkubOrderID != "555" {
		t.Fatalf("result %+v attempt %+v", r, a)
	}
	if e.calls("PlaceLimit") != 1 {
		t.Fatalf("PlaceLimit called %d times: never resend (Principle VII)", e.calls("PlaceLimit"))
	}
	if e.calls("OpenOrders") != 1 {
		t.Fatalf("calls %v", e.ex.Calls)
	}
	// It is a live order again, so the TTL cancel applies to it.
	e.clk.Advance(60 * time.Second)
	e.svc.Wait()
	if e.calls("Cancel") != 1 {
		t.Fatalf("a recovered open order must still be cancelled after the TTL: %v", e.ex.Calls)
	}
}

func TestUncertainThenFoundInHistoryFilled(t *testing.T) {
	e := newEnv(t)
	uncertain(e)
	e.ex.HistoryList = []domain.ExchangeOrder{{ID: "556", ClientID: "attempt-1", Side: domain.Buy, Rate: d("100"), Amount: d("100")}}
	e.ex.Info = domain.ExchangeOrder{ID: "556", Side: domain.Buy, Rate: d("100"), Amount: d("100"), Filled: d("100"), Fee: d("0.25"), Status: domain.StatusFilled}
	r := e.place()
	a := e.attempt(r.AttemptID)
	if r.Status != domain.StatusFilled || a.Status != domain.StatusFilled || a.BitkubOrderID != "556" {
		t.Fatalf("result %+v attempt %+v", r, a)
	}
	if len(e.store.FillList) != 1 {
		t.Fatalf("fills = %+v", e.store.FillList)
	}
	f := e.store.FillList[0]
	if f.AttemptID != a.ID || !f.Quantity.Equal(d("1")) || !f.Price.Equal(d("100")) || !f.FeeTHB.Equal(d("0.25")) {
		t.Fatalf("fill = %+v", f)
	}
	if e.calls("PlaceLimit") != 1 || e.calls("OrderInfo") != 1 {
		t.Fatalf("calls %v", e.ex.Calls)
	}
}

func TestUncertainHistoryMatchWithoutClientID(t *testing.T) {
	e := newEnv(t) // H4: history may not return client_id; fall back to side, amount and rate after submit time
	uncertain(e)
	e.ex.HistoryList = []domain.ExchangeOrder{
		{ID: "other", Side: domain.Buy, Rate: d("100"), Amount: d("250")},                             // wrong amount
		{ID: "late", Side: domain.Buy, Rate: d("100"), Amount: d("100"), Time: start.Add(-time.Hour)}, // before we submitted
		{ID: "mine", Side: domain.Buy, Rate: d("100"), Amount: d("100"), Time: start.Add(time.Second)},
	}
	e.ex.Info = domain.ExchangeOrder{ID: "mine", Rate: d("100"), Amount: d("100"), Filled: d("100"), Status: domain.StatusFilled}
	r := e.place()
	if r.Status != domain.StatusFilled || e.attempt(r.AttemptID).BitkubOrderID != "mine" {
		t.Fatalf("%+v", r)
	}
}

func TestUncertainNotFoundStaysUnknownAndBlocksBuys(t *testing.T) {
	e := newEnv(t)
	uncertain(e)
	r := e.place()
	a := e.attempt(r.AttemptID)
	if r.Status != domain.StatusUnknown || a.Status != domain.StatusUnknown || a.BitkubOrderID != "" {
		t.Fatalf("result %+v attempt %+v", r, a)
	}
	if e.calls("OpenOrders") != 1 || e.calls("History") != 1 || e.calls("PlaceLimit") != 1 {
		t.Fatalf("calls %v", e.ex.Calls)
	}
	delete(e.ex.Err, "PlaceLimit")
	// A new buy is refused while an attempt is unknown, and nothing is sent.
	r2 := e.place()
	if r2.Status != domain.StatusRejected || r2.Reason != "reconciled" || e.calls("PlaceLimit") != 1 {
		t.Fatalf("%+v calls %v", r2, e.ex.Calls)
	}
}

func TestUncertainLookupErrorsKeepItUnknown(t *testing.T) {
	for _, m := range []string{"OpenOrders", "History"} {
		e := newEnv(t)
		uncertain(e)
		e.ex.Err[m] = errors.New("down")
		if r := e.place(); r.Status != domain.StatusUnknown {
			t.Fatalf("%s error: %+v", m, r)
		}
		if e.calls("PlaceLimit") != 1 {
			t.Fatal("resent after a failed lookup")
		}
	}
	e := newEnv(t) // found in history but OrderInfo fails: unknown, with the order ID kept for reconciliation
	uncertain(e)
	e.ex.HistoryList = []domain.ExchangeOrder{{ID: "556", ClientID: "attempt-1", Side: domain.Buy}}
	e.ex.Err["OrderInfo"] = errors.New("down")
	r := e.place()
	if a := e.attempt(r.AttemptID); r.Status != domain.StatusUnknown || a.Status != domain.StatusUnknown || a.BitkubOrderID != "556" {
		t.Fatalf("%+v %+v", r, a)
	}
}

func TestUncertainWhenStoreCannotRecordUnknown(t *testing.T) {
	e := newEnv(t)
	uncertain(e)
	e.store.Err["UpdateAttempt"] = errors.New("disk")
	r, err := e.svc.Place(context.Background(), Request{Coin: "BTC", AmountTHB: d("100")}, d("100"))
	if err == nil && r.Status != domain.StatusUnknown {
		t.Fatalf("%+v", r)
	}
	if e.calls("PlaceLimit") != 1 {
		t.Fatal("resent")
	}
}
