package bitkub

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"golang.org/x/time/rate"

	"moon/internal/domain"
	"moon/internal/secret"
)

func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v3/servertime" {
			w.Write([]byte("1699381086593"))
			return
		}
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, srv.Client())
	c.SetCredentials(secret.New("my-key"), secret.New("test-secret"))
	for g := range c.limiters { // tests should not wait on rate limits
		c.limiters[g] = rate.NewLimiter(rate.Inf, 1)
	}
	return c
}

func TestSignedGetSendsHeadersAndValidSignature(t *testing.T) {
	var got *http.Request
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Write([]byte(`{"error":0,"result":[]}`))
	})
	q := map[string]string{"sym": "btc_thb"}
	if _, err := c.get(context.Background(), grpOpenOrders, "/api/v3/market/my-open-orders", q, true); err != nil {
		t.Fatal(err)
	}
	if got.Header.Get("X-BTK-APIKEY") != "my-key" || got.Header.Get("X-BTK-TIMESTAMP") != "1699381086593" {
		t.Fatalf("headers: %v", got.Header)
	}
	want := sign("test-secret", "1699381086593GET/api/v3/market/my-open-orders?sym=btc_thb")
	if got.Header.Get("X-BTK-SIGN") != want {
		t.Fatalf("sign = %s, want %s", got.Header.Get("X-BTK-SIGN"), want)
	}
}

func TestPublicGetIsNotSigned(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-BTK-SIGN") != "" || r.Header.Get("X-BTK-APIKEY") != "" {
			t.Error("public call carried credentials")
		}
		w.Write([]byte(`[]`))
	})
	if _, err := c.get(context.Background(), grpBook, "/api/v3/market/asks", map[string]string{"sym": "btc_thb", "lmt": "1"}, false); err != nil {
		t.Fatal(err)
	}
}

func TestSignedCallWithoutCredentialsFailsBeforeSending(t *testing.T) {
	var hits atomic.Int32
	c := newTestClient(t, func(http.ResponseWriter, *http.Request) { hits.Add(1) })
	c.SetCredentials(secret.Secret{}, secret.Secret{})
	if _, err := c.get(context.Background(), grpOpenOrders, "/x", nil, true); err == nil || hits.Load() != 0 {
		t.Fatalf("err=%v hits=%d", err, hits.Load())
	}
}

func TestPostBodyRendersNumbersWithoutTrailingZeros(t *testing.T) {
	b, err := placeBody("btc_thb", decimal.RequireFromString("1000.00"), decimal.RequireFromString("1250000.50"), "cid-1")
	if err != nil {
		t.Fatal(err)
	}
	want := `{"sym":"btc_thb","amt":1000,"rat":1250000.5,"typ":"limit","client_id":"cid-1"}`
	if string(b) != want {
		t.Fatalf("body = %s\nwant   %s", b, want)
	}
	b, _ = placeBody("btc_thb", decimal.RequireFromString("0.00010000"), decimal.NewFromInt(3000000), "c")
	if !strings.Contains(string(b), `"amt":0.0001,`) || strings.Contains(string(b), "e-") {
		t.Fatalf("small number rendered badly: %s", b)
	}
}

func TestSymbolIsLowercaseCoinFirst(t *testing.T) {
	if got := symbolOf("BTC"); got != "btc_thb" {
		t.Fatalf("got %s", got)
	}
}

func TestErrorMapping(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"v3 numeric", 200, `{"error":18}`, "bitkub_18"},
		{"v3 bad key", 200, `{"error":3}`, "bitkub_3"},
		{"v4 code", 400, `{"code":"A1001-CW","message":"no permission"}`, "bitkub_A1001-CW"},
		{"v4 code on 200", 200, `{"code":"V1004-CW","message":"expired"}`, "bitkub_V1004-CW"},
		{"429", 429, ``, "rate_limited"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			})
			_, err := c.get(context.Background(), grpOpenOrders, "/api/v3/x", nil, true)
			var xe *domain.ExchangeError
			if !errors.As(err, &xe) || xe.Code != tc.want {
				t.Fatalf("err = %v, want code %s", err, tc.want)
			}
		})
	}
}

func Test429BlocksFurtherCallsWithoutSending(t *testing.T) {
	var hits atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(429)
	})
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	_, _ = c.get(context.Background(), grpBook, "/api/v3/market/asks", nil, false)
	_, err := c.get(context.Background(), grpOpenOrders, "/api/v3/x", nil, true)
	var xe *domain.ExchangeError
	if !errors.As(err, &xe) || xe.Code != "rate_limited" || hits.Load() != 1 {
		t.Fatalf("err=%v hits=%d", err, hits.Load())
	}
	now = now.Add(31 * time.Second) // block over
	_, _ = c.get(context.Background(), grpBook, "/api/v3/market/asks", nil, false)
	if hits.Load() != 2 {
		t.Fatalf("hits after block = %d, want 2", hits.Load())
	}
}

func TestPostUncertainOnTransportErrorOr5xx_NotOn4xxOr429(t *testing.T) {
	body := []byte(`{"sym":"btc_thb"}`)
	tests := []struct {
		name          string
		h             http.HandlerFunc
		wantUncertain bool
	}{
		{"connection dropped", func(w http.ResponseWriter, r *http.Request) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
		}, true},
		{"500", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }, true},
		{"200 with garbage", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>")) }, true},
		{"v3 error 18 is a definite refusal", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"error":18}`)) }, false},
		{"429 was not accepted", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) }, false},
		{"ok", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"error":0,"result":{"id":"1"}}`)) }, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(t, tc.h)
			_, err := c.post(context.Background(), grpPlace, "/api/v3/market/place-bid", body)
			if got := errors.Is(err, domain.ErrUncertain); got != tc.wantUncertain {
				t.Fatalf("uncertain = %v (err %v), want %v", got, err, tc.wantUncertain)
			}
		})
	}
}

func TestPostTimeoutIsUncertain(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { time.Sleep(300 * time.Millisecond) })
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := c.post(ctx, grpPlace, "/api/v3/market/place-bid", []byte(`{}`))
	if !errors.Is(err, domain.ErrUncertain) {
		t.Fatalf("err = %v, want ErrUncertain", err)
	}
}

func TestLimitersSitBelowDocumentedLimits(t *testing.T) {
	documented := map[group]float64{grpPlace: 150, grpCancel: 200, grpOpenOrders: 150, grpHistory: 100,
		grpOrderInfo: 100, grpBook: 100, grpServerTime: 200, grpBalances: 150}
	c := New("http://x", nil)
	for g, max := range documented {
		l, ok := c.limiters[g]
		if !ok || float64(l.Limit()) >= max {
			t.Errorf("group %d: limiter %v not below %v/s", g, l, max)
		}
	}
}

func TestErrorsNeverContainCredentials(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"error":6}`)) })
	_, err := c.get(context.Background(), grpOpenOrders, "/api/v3/x", nil, true)
	if err == nil || strings.Contains(err.Error(), "test-secret") || strings.Contains(err.Error(), "my-key") {
		t.Fatalf("err = %v", err)
	}
}
