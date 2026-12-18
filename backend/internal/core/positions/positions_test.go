package positions

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
	"moon/internal/testutil"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

type rig struct {
	ex       *testutil.FakeExchange
	store    *testutil.FakeStore
	svc      Service
	canceled []string
}

func newRig(t *testing.T) *rig {
	r := &rig{ex: testutil.NewFakeExchange(), store: testutil.NewFakeStore()}
	ctx := context.Background()
	for _, a := range []domain.Attempt{
		{ID: "a1", Coin: "ETH", Side: domain.Buy, Status: domain.StatusOpen},
		{ID: "a2", Coin: "DOGE", Side: domain.Buy, Status: domain.StatusFilled}, // terminal: not in the coin set
	} {
		if err := r.store.SaveAttempt(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	r.ex.BalanceList = []domain.Balance{
		{Currency: "THB", Available: d("500"), Total: d("500")},
		{Currency: "BTC", Available: d("0"), Total: d("0.01")}, // all of it reserved in an order still counts
		{Currency: "XRP", Available: d("0"), Total: d("0")},
	}
	r.ex.OpenByCoin = map[string][]domain.ExchangeOrder{
		"BTC": {{ID: "b1", Coin: "BTC", Side: domain.Sell, Rate: d("100"), Amount: d("0.01"), Status: domain.StatusOpen}},
		"ETH": {{ID: "e1", Coin: "ETH", Side: domain.Buy, Rate: d("50"), Amount: d("100"), Status: domain.StatusOpen}},
	}
	r.svc = Service{Ex: r.ex, Store: r.store, Cancel: func(_ context.Context, coin string, sd domain.Side, id string) (domain.Status, error) {
		r.canceled = append(r.canceled, coin+"/"+string(sd)+"/"+id)
		return domain.StatusCancelled, nil
	}}
	return r
}

func TestCoinSetIsNonTerminalAttemptsPlusNonZeroBalances(t *testing.T) {
	r := newRig(t)
	got, err := r.svc.Coins(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"BTC", "ETH"}; !reflect.DeepEqual(got, want) { // no THB, no DOGE (terminal), no XRP (zero)
		t.Fatalf("coins = %v, want %v", got, want)
	}
}

func TestOpenListsEveryCoinWithFilledAmount(t *testing.T) {
	r := newRig(t)
	r.ex.Info = domain.ExchangeOrder{Filled: d("40"), Status: domain.StatusPartiallyFilled}
	list, err := r.svc.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != "b1" || list[1].ID != "e1" {
		t.Fatalf("list = %+v", list)
	}
	if e := list[1]; !e.FilledKnown || !e.Filled.Equal(d("40")) || e.Status != domain.StatusPartiallyFilled {
		t.Fatalf("partial fill not shown: %+v", e)
	}
}

func TestOpenKeepsAnOrderWhoseFillCannotBeRead(t *testing.T) {
	r := newRig(t)
	r.ex.Err["OrderInfo"] = errors.New("down")
	list, err := r.svc.Open(context.Background())
	if err != nil || len(list) != 2 || list[0].FilledKnown {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
}

func TestCancelFindsTheOrdersCoinAndSide(t *testing.T) {
	r := newRig(t)
	st, err := r.svc.CancelOrder(context.Background(), "b1")
	if err != nil || st != domain.StatusCancelled {
		t.Fatalf("status %s, err %v", st, err)
	}
	if want := []string{"BTC/sell/b1"}; !reflect.DeepEqual(r.canceled, want) {
		t.Fatalf("canceled = %v", r.canceled)
	}
}

func TestCancelOfAnUnknownOrderIsBitkub21(t *testing.T) {
	r := newRig(t)
	_, err := r.svc.CancelOrder(context.Background(), "nope")
	var xe *domain.ExchangeError
	if !errors.As(err, &xe) || xe.Code != "bitkub_21" || len(r.canceled) != 0 {
		t.Fatalf("err = %v, canceled = %v", err, r.canceled)
	}
}
