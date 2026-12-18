package bitkub

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// testdata/asks_btc_thb.json and bids_btc_thb.json are the public asks/bids?sym=btc_thb&lmt=1 responses
// recorded on 2026-12-19: {"error":0,"result":[{"price":"...","size":"...","timestamp":<ms>,...}]}.
func TestBestAskAndBidFromRecordedFixtures(t *testing.T) {
	asks, _ := os.ReadFile("testdata/asks_btc_thb.json")
	bids, _ := os.ReadFile("testdata/bids_btc_thb.json")
	var paths []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path+"?"+r.URL.RawQuery)
		if strings.HasSuffix(r.URL.Path, "asks") {
			w.Write(asks)
		} else {
			w.Write(bids)
		}
	})
	fixed := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return fixed }
	ask, err := c.BestAsk(context.Background(), "BTC")
	if err != nil {
		t.Fatal(err)
	}
	bid, err := c.BestBid(context.Background(), "BTC")
	if err != nil {
		t.Fatal(err)
	}
	if !ask.Price.Equal(decimal.RequireFromString("1546820.39")) || !bid.Price.Equal(decimal.RequireFromString("1546124.05")) {
		t.Fatalf("ask %s bid %s", ask.Price, bid.Price)
	}
	// Freshness is when we fetched it, not the resting order's own timestamp, which can be hours old.
	if !ask.FetchedAt.Equal(fixed) || !bid.FetchedAt.Equal(fixed) {
		t.Fatalf("fetched at %v / %v", ask.FetchedAt, bid.FetchedAt)
	}
	if paths[0] != "/api/v3/market/asks?lmt=1&sym=btc_thb" || paths[1] != "/api/v3/market/bids?lmt=1&sym=btc_thb" {
		t.Fatalf("paths = %v", paths)
	}
}

func TestQuotesFailClosed(t *testing.T) {
	for name, body := range map[string]string{
		"empty book":   `{"error":0,"result":[]}`,
		"no result":    `{"error":0}`,
		"zero price":   `{"error":0,"result":[{"price":"0"}]}`,
		"bad price":    `{"error":0,"result":[{"price":"abc"}]}`,
		"negative":     `{"error":0,"result":[{"price":"-1"}]}`,
		"bitkub error": `{"error":11}`,
	} {
		t.Run(name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) })
			if _, err := c.BestAsk(context.Background(), "BTC"); err == nil {
				t.Fatal("ask: want error")
			}
			if _, err := c.BestBid(context.Background(), "BTC"); err == nil {
				t.Fatal("bid: want error")
			}
		})
	}
}
