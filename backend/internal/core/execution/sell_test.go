package execution

import (
	"context"
	"testing"

	"moon/internal/domain"
	"moon/internal/thai"
)

// sellEnv holds 0.123456789 BTC available (0.5 total, the rest reserved) with a best bid of 99.999.
func sellEnv(t *testing.T) *env {
	e := newEnv(t)
	e.ex.Bid = domain.Quote{Price: d("99.999"), FetchedAt: start}
	e.ex.BalanceList = append(e.ex.BalanceList, domain.Balance{Currency: "BTC", Available: d("0.123456789"), Total: d("0.5")})
	return e
}

func (e *env) sell(req Request, previewPrice string) Result {
	e.t.Helper()
	req.Coin, req.Side = "BTC", domain.Sell
	r, err := e.svc.Place(context.Background(), req, d(previewPrice))
	if err != nil {
		e.t.Fatalf("Place: %v", err)
	}
	return r
}

func TestSellAllUsesAvailableRoundedDown(t *testing.T) {
	e := sellEnv(t)
	p, err := e.svc.Preview(context.Background(), Request{Coin: "BTC", Side: domain.Sell, All: true})
	if err != nil {
		t.Fatal(err)
	}
	if !p.EstCoin.Equal(d("0.12345678")) || !p.Price.Equal(d("99.99")) {
		t.Fatalf("preview = %+v", p)
	}
	r := e.sell(Request{All: true}, "99.99")
	if r.Status != domain.StatusOpen {
		t.Fatalf("result = %+v", r)
	}
	pl := e.ex.Placed[0]
	if pl.Side != domain.Sell || !pl.Amount.Equal(d("0.12345678")) || !pl.Rate.Equal(d("99.99")) || pl.ClientID != r.AttemptID {
		t.Fatalf("placed = %+v", pl)
	}
	a := e.attempt(r.AttemptID)
	if a.Side != domain.Sell || !a.AmountCoin.Equal(d("0.12345678")) || !a.AmountTHB.Equal(d("12.3444434322")) {
		t.Fatalf("attempt = %+v", a)
	}
	if e.calls("BestAsk") != 0 {
		t.Fatal("a sell must price at the bid, not the ask")
	}
}

func TestSellAboveAvailableIsRejectedInThai(t *testing.T) {
	e := sellEnv(t)
	r := e.sell(Request{AmountCoin: d("0.2")}, "99.99") // 0.5 total, but only 0.123456789 available
	if r.Status != domain.StatusRejected || r.Reason != string(domain.CheckBalance) || thai.Must(r.Reason) == "" {
		t.Fatalf("result = %+v", r)
	}
	if len(e.ex.Placed) != 0 {
		t.Fatal("order sent")
	}
}

func TestSellBelowMinimumIsRejected(t *testing.T) {
	e := sellEnv(t)
	r := e.sell(Request{AmountCoin: d("0.05")}, "99.99") // 0.05 x 99.99 = 4.9995 THB, minimum 10
	if r.Status != domain.StatusRejected || r.Reason != string(domain.CheckMinOrder) {
		t.Fatalf("result = %+v", r)
	}
	if len(e.ex.Placed) != 0 {
		t.Fatal("order sent")
	}
}

func TestSellRejectsWhenBidFell(t *testing.T) {
	e := sellEnv(t)
	e.ex.Bid.Price = d("99.5")
	if r := e.sell(Request{AmountCoin: d("0.11")}, "99.99"); r.Reason != "price_moved" || len(e.ex.Placed) != 0 {
		t.Fatalf("result = %+v", r)
	}
}

func TestSellWorksWithoutTicker(t *testing.T) {
	e := sellEnv(t)
	e.ex.Err["Ticker"] = context.DeadlineExceeded
	if r := e.sell(Request{AmountCoin: d("0.11")}, "99.99"); r.Status != domain.StatusOpen {
		t.Fatalf("exits must work when the ticker is down (Principle II): %+v", r)
	}
}
