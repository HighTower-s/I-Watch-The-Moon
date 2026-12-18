package bitkub

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/shopspring/decimal"
)

// testdata/ticker_btc_thb.json is the public GET /api/v3/market/ticker?sym=btc_thb response recorded on
// 2026-12-19. It confirms hypothesis H8: a bare JSON array (no error/result envelope) whose items carry
// highest_bid, lowest_ask and quote_volume (24h THB) as strings, with the symbol in uppercase (BTC_THB).
func TestTickerParsesRecordedFixture(t *testing.T) {
	body, _ := os.ReadFile("testdata/ticker_btc_thb.json")
	var query string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		if r.Header.Get("X-BTK-SIGN") != "" {
			t.Error("ticker is public and must not be signed")
		}
		w.Write(body)
	})
	tk, err := c.Ticker(context.Background(), "BTC")
	if err != nil {
		t.Fatal(err)
	}
	if query != "sym=btc_thb" {
		t.Fatalf("query = %q (lowercase, coin first: B18)", query)
	}
	if tk.Sym != "btc_thb" || !tk.HighestBid.Equal(decimal.RequireFromString("1546124.05")) ||
		!tk.LowestAsk.Equal(decimal.RequireFromString("1546820.4")) || !tk.QuoteVolume.Equal(decimal.RequireFromString("156531060.72")) ||
		tk.FetchedAt.IsZero() {
		t.Fatalf("ticker = %+v", tk)
	}
}

func TestTickerFailsClosed(t *testing.T) {
	for name, body := range map[string]string{
		"empty array":    `[]`,
		"other symbol":   `[{"symbol":"ETH_THB","highest_bid":"1","lowest_ask":"2","quote_volume":"3"}]`,
		"bad decimal":    `[{"symbol":"BTC_THB","highest_bid":"x","lowest_ask":"2","quote_volume":"3"}]`,
		"missing field":  `[{"symbol":"BTC_THB","highest_bid":"1","lowest_ask":"2"}]`,
		"not json":       `<html>`,
		"envelope empty": `{"error":0,"result":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) })
			if _, err := c.Ticker(context.Background(), "BTC"); err == nil {
				t.Fatal("want error")
			}
		})
	}
}
