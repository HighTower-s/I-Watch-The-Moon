package bitkub

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// Bodies follow the examples in rest-v3.md (my-open-orders, order-info, my-order-history); they are not recordings.
func TestOpenOrders(t *testing.T) {
	var q string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q = r.URL.RawQuery
		w.Write([]byte(`{"error":0,"result":[
		 {"id":"278465822","side":"buy","type":"limit","rate":"10","fee":"0.25","credit":"0","amount":"100","receive":"9.975","client_id":"cid-1","ts":1707220636000},
		 {"id":"9","side":"sell","type":"limit","rate":"15000","fee":"35.01","credit":"35.01","amount":"0.93333334","receive":"14000","client_id":"","ts":1702543272000}]}`))
	})
	got, err := c.OpenOrders(context.Background(), "BTC")
	if err != nil {
		t.Fatal(err)
	}
	if q != "sym=btc_thb" || len(got) != 2 {
		t.Fatalf("query %q, %d orders", q, len(got))
	}
	b := got[0]
	if b.ID != "278465822" || b.ClientID != "cid-1" || b.Side != domain.Buy || !b.Rate.Equal(dec("10")) ||
		!b.Amount.Equal(dec("100")) || b.Status != domain.StatusOpen || b.Coin != "BTC" || !b.Time.Equal(time.UnixMilli(1707220636000)) {
		t.Fatalf("buy = %+v", b)
	}
	// "amount" is coin on a sell: it must not be read as THB.
	if s := got[1]; s.Side != domain.Sell || !s.Amount.Equal(dec("0.93333334")) {
		t.Fatalf("sell = %+v", s)
	}
}

func TestOrderInfoStatuses(t *testing.T) {
	tests := []struct {
		name, body string
		status     domain.Status
		filled     string
	}{
		{"filled", `{"error":0,"result":{"id":"289","client_id":"","amount":"4000","rate":291000,"fee":10,"credit":10,"filled":3999.97,"total":4000,"status":"filled","partial_filled":false,"remaining":0}}`, domain.StatusFilled, "3999.97"},
		{"cancelled with a partial fill", `{"error":0,"result":{"id":"289","amount":"4000","rate":291000,"fee":1,"filled":1000,"status":"cancelled","partial_filled":true,"remaining":3000}}`, domain.StatusCancelled, "1000"},
		{"unfilled and untouched", `{"error":0,"result":{"id":"289","amount":"4000","rate":291000,"fee":0,"filled":0,"status":"unfilled","partial_filled":false,"remaining":4000}}`, domain.StatusOpen, "0"},
		{"unfilled but partly filled", `{"error":0,"result":{"id":"289","amount":"4000","rate":291000,"fee":1,"filled":500,"status":"unfilled","partial_filled":true,"remaining":3500}}`, domain.StatusPartiallyFilled, "500"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var q string
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { q = r.URL.RawQuery; w.Write([]byte(tc.body)) })
			o, err := c.OrderInfo(context.Background(), "BTC", domain.Buy, "289")
			if err != nil {
				t.Fatal(err)
			}
			if q != "id=289&sd=buy&sym=btc_thb" {
				t.Fatalf("query %q", q)
			}
			if o.Status != tc.status || !o.Filled.Equal(dec(tc.filled)) || o.ID != "289" || !o.Amount.Equal(dec("4000")) || !o.Rate.Equal(dec("291000")) {
				t.Fatalf("order = %+v", o)
			}
		})
	}
}

func TestOrderInfoFailsClosedOnUnknownStatus(t *testing.T) {
	for name, body := range map[string]string{
		"new status":  `{"error":0,"result":{"id":"1","amount":"1","rate":1,"filled":0,"status":"weird"}}`,
		"no result":   `{"error":0}`,
		"bad decimal": `{"error":0,"result":{"id":"1","amount":"x","rate":1,"filled":0,"status":"filled"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) })
			if _, err := c.OrderInfo(context.Background(), "BTC", domain.Buy, "1"); err == nil {
				t.Fatal("want error (H6: status values may have changed)")
			}
		})
	}
}

func TestHistoryFollowsKeysetPages(t *testing.T) {
	var queries []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		if r.URL.Query().Get("cursor") == "" {
			w.Write([]byte(`{"error":0,"result":[{"order_id":"A","client_id":"cid-1","side":"buy","rate":"2500000.00","fee":"25.00","amount":"1000.00","ts":1755850086843}],"pagination":{"cursor":"CUR2","has_next":true}}`))
			return
		}
		w.Write([]byte(`{"error":0,"result":[{"order_id":"B","client_id":"","side":"sell","rate":"10","fee":"0","amount":"2","ts":1755850086900}],"pagination":{"cursor":"","has_next":false}}`))
	})
	since := time.UnixMilli(1755850000000)
	got, err := c.History(context.Background(), "BTC", since)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "A" || got[0].ClientID != "cid-1" || !got[0].Amount.Equal(dec("1000")) || got[1].ID != "B" || got[1].Side != domain.Sell {
		t.Fatalf("got %+v", got)
	}
	if len(queries) != 2 || !strings.Contains(queries[0], "pagination_type=keyset") || !strings.Contains(queries[0], "start=1755850000000") ||
		!strings.Contains(queries[0], "sym=btc_thb") || !strings.Contains(queries[1], "cursor=CUR2") {
		t.Fatalf("queries = %v", queries)
	}
}

func TestHistoryStopsAtPageCap(t *testing.T) {
	var n int
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		n++
		w.Write([]byte(`{"error":0,"result":[],"pagination":{"cursor":"again","has_next":true}}`))
	})
	if _, err := c.History(context.Background(), "BTC", time.Now()); err == nil || n > maxHistoryPages {
		t.Fatalf("err=%v pages=%d: an endless cursor must fail, not loop", err, n)
	}
}

func TestCancelBody(t *testing.T) {
	var path, body string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path, body = r.URL.Path, string(b)
		w.Write([]byte(`{"error":0}`))
	})
	if err := c.Cancel(context.Background(), "BTC", domain.Buy, "123"); err != nil {
		t.Fatal(err)
	}
	if path != "/api/v3/market/cancel-order" || body != `{"sym":"btc_thb","id":"123","sd":"buy"}` {
		t.Fatalf("path %q body %s", path, body)
	}
	c2 := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"error":21}`)) })
	err := c2.Cancel(context.Background(), "BTC", domain.Buy, "123")
	if err == nil || !strings.Contains(err.Error(), "bitkub_21") {
		t.Fatalf("err = %v", err)
	}
}
