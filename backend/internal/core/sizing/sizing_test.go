package sizing

import (
	"errors"
	"go/parser"
	"go/token"
	"testing"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func sym(min, qstep, pstep string) domain.Symbol {
	return domain.Symbol{Sym: "btc_thb", MinQuoteSize: d(min), QuantityStep: d(qstep), PriceStep: d(pstep), Tradable: true}
}

func TestBuy(t *testing.T) {
	tests := []struct {
		name               string
		amount, ask        string
		s                  domain.Symbol
		wantQty, wantPrice string
		wantNotional       string
		wantErr            error
	}{
		{"exact division", "1000", "500000", sym("10", "0.00000001", "0.01"), "0.002", "500000", "1000", nil},
		{"quantity rounds down, never up", "100", "3", sym("10", "0.01", "0.01"), "33.33", "3", "99.99", nil},
		{"price rounds up to stay marketable", "100", "10.004", sym("10", "0.0001", "0.01"), "9.99", "10.01", "99.9999", nil},
		{"exactly the minimum passes", "10", "1", sym("10", "1", "1"), "10", "1", "10", nil},
		{"one satang below minimum fails", "9.99", "1", sym("10", "0.01", "0.01"), "", "", "", ErrBelowMin},
		{"rounding pushes notional below minimum", "10", "3", sym("10", "1", "1"), "", "", "", ErrBelowMin}, // 3 coins = 9
		{"amount smaller than one step", "1", "500000", sym("0", "0.001", "1"), "", "", "", ErrBelowMin},
		{"zero amount", "0", "5", sym("1", "1", "1"), "", "", "", ErrBadInput},
		{"zero price", "10", "0", sym("1", "1", "1"), "", "", "", ErrBadInput},
		{"missing step fails closed", "10", "5", sym("1", "0", "1"), "", "", "", ErrBadInput},
		{"untradable", "10", "5", domain.Symbol{MinQuoteSize: d("1"), QuantityStep: d("1"), PriceStep: d("1")}, "", "", "", ErrBadInput},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o, err := Buy(d(tc.amount), d(tc.ask), tc.s)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if !o.Quantity.Equal(d(tc.wantQty)) || !o.Price.Equal(d(tc.wantPrice)) || !o.Notional.Equal(d(tc.wantNotional)) {
				t.Fatalf("got qty %s price %s notional %s", o.Quantity, o.Price, o.Notional)
			}
			if o.Notional.GreaterThan(d(tc.amount)) {
				t.Fatalf("spends %s, more than the %s asked", o.Notional, tc.amount)
			}
		})
	}
}

func TestSell(t *testing.T) {
	s := sym("10", "0.0001", "0.5")
	o, err := Sell(d("0.12349"), d("100.7"), s)
	if err != nil {
		t.Fatal(err)
	}
	// quantity down to 0.1234, price down to 100.5 so the sell still crosses the bid.
	if !o.Quantity.Equal(d("0.1234")) || !o.Price.Equal(d("100.5")) || !o.Notional.Equal(d("12.4017")) {
		t.Fatalf("got %+v", o)
	}
	if _, err := Sell(d("0.01"), d("100"), s); !errors.Is(err, ErrBelowMin) {
		t.Fatalf("want ErrBelowMin, got %v", err)
	}
}

// Principle VIII: no floats anywhere in the sizing code.
func TestNoFloats(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "sizing.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range f.Unresolved {
		if id.Name == "float32" || id.Name == "float64" {
			t.Fatalf("sizing.go uses %s", id.Name)
		}
	}
	for _, imp := range f.Imports {
		if imp.Path.Value == `"math"` {
			t.Fatal("sizing.go imports math")
		}
	}
}
