package httpapi

import (
	"context"
	"testing"

	"moon/internal/core/positions"
	"moon/internal/domain"
)

type fakeBook struct {
	list     []positions.Order
	err      error
	canceled []string
	st       domain.Status
}

func (f *fakeBook) Open(context.Context) ([]positions.Order, error) { return f.list, f.err }
func (f *fakeBook) CancelOrder(_ context.Context, id string) (domain.Status, error) {
	f.canceled = append(f.canceled, id)
	return f.st, f.err
}

func TestOpenOrdersShowsFilledOrNull(t *testing.T) {
	r := newRig(t)
	r.srv.Orders = &fakeBook{list: []positions.Order{
		{ExchangeOrder: domain.ExchangeOrder{ID: "1", Coin: "BTC", Side: domain.Buy, Rate: d("100"), Amount: d("50"), Filled: d("20"), Status: domain.StatusPartiallyFilled}, FilledKnown: true},
		{ExchangeOrder: domain.ExchangeOrder{ID: "2", Coin: "ETH", Side: domain.Sell, Rate: d("10"), Amount: d("2"), Status: domain.StatusOpen}},
	}}
	w := r.call("GET", "/api/orders/open", "")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	os := body(t, w)["orders"].([]any)
	a, b := os[0].(map[string]any), os[1].(map[string]any)
	if a["filled"] != "20" || a["price"] != "100" || a["side"] != "buy" || a["status"] != "partially_filled" || b["filled"] != nil {
		t.Fatalf("orders = %v", os)
	}
}

func TestCancelRouteWorksWithKillSwitchAndMapsBitkub21(t *testing.T) {
	o := newOrderRig(t)
	o.preview() // connects
	o.h.SetKillSwitch(true)
	book := &fakeBook{st: domain.StatusCancelled}
	o.srv.Orders = book
	if w := o.call("POST", "/api/orders/777/cancel", ""); w.Code != 200 || body(t, w)["status"] != "cancelled" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	book.err = &domain.ExchangeError{Code: "bitkub_21"}
	if w := o.call("POST", "/api/orders/778/cancel", ""); w.Code != 400 || errCode(t, w) != "bitkub_21" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := o.call("POST", "/api/orders/bad%20id/cancel", ""); w.Code != 400 || len(book.canceled) != 2 {
		t.Fatalf("bad id: %d, canceled %v", w.Code, book.canceled)
	}
}
