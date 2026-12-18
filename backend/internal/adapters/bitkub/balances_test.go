package bitkub

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

// testdata/balances_v4.json is the response example from rest-v4.md (no key was used to record it),
// with one THB value made non-integral to prove strings become exact decimals.
func TestBalancesParsesFixture(t *testing.T) {
	fixture, err := os.ReadFile("testdata/balances_v4.json")
	if err != nil {
		t.Fatal(err)
	}
	var path string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if r.Header.Get("X-BTK-SIGN") == "" {
			t.Error("balances must be signed")
		}
		w.Write(fixture)
	})
	got, err := c.Balances(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if path != "/api/v4/wallet/balances" || len(got) != 2 {
		t.Fatalf("path %q, %d balances", path, len(got))
	}
	thb := got[1]
	if thb.Currency != "THB" || !thb.Available.Equal(decimal.RequireFromString("10.50")) ||
		!thb.Reserved.Equal(decimal.NewFromInt(10)) || !thb.Total.Equal(decimal.RequireFromString("20.5")) {
		t.Fatalf("THB = %+v", thb)
	}
	if got[0].Currency != "BTC" || !got[0].Total.Equal(decimal.NewFromInt(1100)) || got[0].FetchedAt.IsZero() {
		t.Fatalf("BTC = %+v", got[0])
	}
}

func TestBalancesFailsClosed(t *testing.T) {
	tests := map[string]string{
		"bad decimal":    `{"code":"0","data":[{"currency":"THB","available":"abc","reserved":"0","total":"0"}]}`,
		"missing data":   `{"code":"0","message":"success"}`,
		"empty currency": `{"code":"0","data":[{"currency":"","available":"1","reserved":"0","total":"1"}]}`,
		"negative":       `{"code":"0","data":[{"currency":"THB","available":"-1","reserved":"0","total":"1"}]}`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) })
			if _, err := c.Balances(context.Background()); err == nil {
				t.Fatal("want error")
			}
		})
	}
}

func TestBalancesMapsBitkubErrors(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		w.Write([]byte(`{"code":"A1001-CW","message":"no permission"}`))
	})
	_, err := c.Balances(context.Background())
	var xe *domain.ExchangeError
	if !errors.As(err, &xe) || xe.Code != "bitkub_A1001-CW" {
		t.Fatalf("err = %v", err)
	}
}
