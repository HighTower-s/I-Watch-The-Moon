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

// sym builds a tradable symbol. base and quote are the coin and THB decimals; the quantity step is deliberately a
// wrong-looking 1 (as BTC_THB reports it) to prove sizing ignores it.
func sym(min string, base, quote int, pstep string) domain.Symbol {
	return domain.Symbol{Sym: "btc_thb", MinQuoteSize: d(min), QuantityStep: d("1"), PriceStep: d(pstep),
		BaseScale: base, QuoteScale: quote, Tradable: true}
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
		// Real BTC_THB values (recorded 2026-12-19): quantity_step "1" must not zero the quantity.
		{"BTC_THB recorded values", "100", "1546820.4", sym("10", 8, 2, "0.01"), "0.00006464", "1546820.4", "100", nil},
		{"THB amount floors to 2 decimals", "100.999", "500", sym("10", 8, 2, "0.01"), "0.20198", "500", "100.99", nil},
		{"coin estimate floors, never rounds up", "100", "3", sym("10", 2, 2, "0.01"), "33.33", "3", "100", nil},
		{"price rounds up to stay marketable", "100", "10.004", sym("10", 4, 2, "0.01"), "9.9900", "10.01", "100", nil},
		{"whole-coin scale", "100", "30", sym("10", 0, 2, "1"), "3", "30", "100", nil},
		{"exactly the minimum passes", "10", "1", sym("10", 8, 2, "1"), "10", "1", "10", nil},
		{"one satang below minimum fails", "9.99", "1", sym("10", 8, 2, "0.01"), "", "", "", ErrBelowMin},
		{"flooring pushes it below the minimum", "10.009", "1", sym("10.01", 8, 2, "0.01"), "", "", "", ErrBelowMin},
		{"price so high no coin is bought", "10", "10000000000", sym("10", 8, 2, "1"), "", "", "", ErrBelowMin},
		{"zero amount", "0", "5", sym("1", 8, 2, "1"), "", "", "", ErrBadInput},
		{"zero price", "10", "0", sym("1", 8, 2, "1"), "", "", "", ErrBadInput},
		{"missing price step fails closed", "10", "5", sym("1", 8, 2, "0"), "", "", "", ErrBadInput},
		{"negative scale", "10", "5", sym("1", -1, 2, "1"), "", "", "", ErrBadInput},
		{"untradable", "10", "5", domain.Symbol{MinQuoteSize: d("1"), PriceStep: d("1"), BaseScale: 8, QuoteScale: 2}, "", "", "", ErrBadInput},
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
	// Real BTC_THB scales: 8 coin decimals, price step 0.01. quantity_step "1" must not zero the quantity.
	s := sym("10", 8, 2, "0.01")
	o, err := Sell(d("0.123456789"), d("1546124.057"), s)
	if err != nil {
		t.Fatal(err)
	}
	// quantity down to 8 decimals, price down to 0.01 so the sell still crosses the bid.
	if !o.Quantity.Equal(d("0.12345678")) || !o.Price.Equal(d("1546124.05")) || !o.Notional.Equal(d("190879.4966935590")) {
		t.Fatalf("got %+v", o)
	}
	if _, err := Sell(d("0.000001"), d("1546124.05"), s); !errors.Is(err, ErrBelowMin) { // 1.55 THB
		t.Fatalf("want ErrBelowMin, got %v", err)
	}
	o, err = Sell(d("1.239"), d("100.5"), sym("10", 2, 2, "0.5"))
	if err != nil || !o.Quantity.Equal(d("1.23")) || !o.Price.Equal(d("100.5")) || !o.Notional.Equal(d("123.615")) {
		t.Fatalf("2-decimal coin: %+v %v", o, err)
	}
	if _, err := Sell(d("1"), d("100"), sym("10", 8, 2, "0")); !errors.Is(err, ErrBadInput) {
		t.Fatalf("want ErrBadInput, got %v", err)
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
