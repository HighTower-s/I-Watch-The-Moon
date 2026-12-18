package bitkub

import (
	"context"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// testdata/symbols_sample.json is a trimmed copy of the public GET /api/v3/market/symbols response
// (recorded 2026-12-19): an active THB pair, a stopped THB pair, a USDT pair and one with a fine quantity step.
func symbolsServer(t *testing.T, hits *atomic.Int32, body []byte) *Client {
	return newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write(body)
	})
}

func TestSymbolsFiltersToTHBAndMapsFields(t *testing.T) {
	body, _ := os.ReadFile("testdata/symbols_sample.json")
	var hits atomic.Int32
	c := symbolsServer(t, &hits, body)
	got, err := c.Symbols(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]int{}
	for i, s := range got {
		by[s.Sym] = i
	}
	if len(got) != 3 {
		t.Fatalf("want 3 THB symbols, got %d: %+v", len(got), got)
	}
	if _, bad := by["btc_usdt"]; bad {
		t.Fatal("a non-THB pair was returned (FR-019)")
	}
	btc := got[by["btc_thb"]]
	if !btc.Tradable || !btc.MinQuoteSize.Equal(decimal.NewFromInt(10)) || !btc.PriceStep.Equal(decimal.RequireFromString("0.01")) ||
		!btc.QuantityStep.Equal(decimal.NewFromInt(1)) || btc.BaseScale != 8 || btc.QuoteScale != 2 || btc.FetchedAt.IsZero() {
		t.Fatalf("btc = %+v", btc)
	}
	if got[by["wan_thb"]].Tradable {
		t.Fatal("a stopped, frozen symbol must not be tradable")
	}
	if !got[by["zil_thb"]].QuantityStep.Equal(decimal.RequireFromString("0.00000001")) {
		t.Fatalf("zil = %+v", got[by["zil_thb"]])
	}
}

func TestSymbolsRejectsNonTHBPairs(t *testing.T) {
	body := []byte(`{"error":0,"result":[
	 {"symbol":"BTC_USDT","quote_asset":"USDT","status":"active","min_quote_size":1,"price_step":"0.01","quantity_step":"1"},
	 {"symbol":"ETH_BTC","quote_asset":"BTC","status":"active","min_quote_size":1,"price_step":"0.01","quantity_step":"1"},
	 {"symbol":"FOO_THB","quote_asset":"USDT","status":"active","min_quote_size":1,"price_step":"0.01","quantity_step":"1"}]}`)
	var hits atomic.Int32
	got, err := symbolsServer(t, &hits, body).Symbols(context.Background())
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestSymbolsSkipsMalformedRowsButKeepsTheRest(t *testing.T) {
	body := []byte(`{"error":0,"result":[
	 {"symbol":"BAD_THB","quote_asset":"THB","status":"active","min_quote_size":"abc","price_step":"0.01","quantity_step":"1"},
	 {"symbol":"ZERO_THB","quote_asset":"THB","status":"active","min_quote_size":10,"price_step":"0","quantity_step":"1"},
	 {"symbol":"OK_THB","quote_asset":"THB","status":"active","min_quote_size":10,"price_step":"0.01","quantity_step":"1","base_asset_scale":8,"quote_asset_scale":2}]}`)
	var hits atomic.Int32
	got, err := symbolsServer(t, &hits, body).Symbols(context.Background())
	if err != nil || len(got) != 1 || got[0].Sym != "ok_thb" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestSymbolsSkipsRowsWithoutScales(t *testing.T) {
	body := []byte(`{"error":0,"result":[
	 {"symbol":"NOSCALE_THB","quote_asset":"THB","status":"active","min_quote_size":10,"price_step":"0.01","quantity_step":"1"},
	 {"symbol":"NEG_THB","quote_asset":"THB","status":"active","min_quote_size":10,"price_step":"0.01","quantity_step":"1","base_asset_scale":-1,"quote_asset_scale":2}]}`)
	var hits atomic.Int32
	got, err := symbolsServer(t, &hits, body).Symbols(context.Background())
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestSymbolsCachedFiveMinutesAndFailsClosedAfter(t *testing.T) {
	body, _ := os.ReadFile("testdata/symbols_sample.json")
	var hits atomic.Int32
	var fail atomic.Bool
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if fail.Load() {
			w.WriteHeader(500)
			return
		}
		w.Write(body)
	})
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	ctx := context.Background()
	if _, err := c.Symbols(ctx); err != nil {
		t.Fatal(err)
	}
	now = now.Add(4*time.Minute + 59*time.Second)
	if _, err := c.Symbols(ctx); err != nil || hits.Load() != 1 {
		t.Fatalf("within 5 min must use the cache: hits=%d err=%v", hits.Load(), err)
	}
	fail.Store(true)
	now = now.Add(2 * time.Second) // cache expired and Bitkub is failing: no stale data (Principle II)
	if _, err := c.Symbols(ctx); err == nil || hits.Load() != 2 {
		t.Fatalf("expired cache must refetch and fail closed: hits=%d err=%v", hits.Load(), err)
	}
}

func TestSymbolsBadResponseFails(t *testing.T) {
	var hits atomic.Int32
	if _, err := symbolsServer(t, &hits, []byte(`{"error":0}`)).Symbols(context.Background()); err == nil {
		t.Fatal("missing result accepted")
	}
}
