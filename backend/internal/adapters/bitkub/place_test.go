package bitkub

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

func req() domain.PlaceRequest {
	return domain.PlaceRequest{Coin: "BTC", Side: domain.Buy, Amount: decimal.RequireFromString("100.00"),
		Rate: decimal.RequireFromString("1546820.40"), ClientID: "cid-1"}
}

// The response shape follows rest-v3.md (place-bid): {"error":0,"result":{"id","amt","rat","fee","rec","ts","ci"}}.
func TestPlaceLimitSendsBidBodyAndParsesResult(t *testing.T) {
	var path, body, sign string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path, body, sign = r.URL.Path, string(b), r.Header.Get("X-BTK-SIGN")
		w.Write([]byte(`{"error":0,"result":{"id":"123","typ":"limit","amt":100,"rat":1546820.4,"fee":0.25,"cre":0,"rec":0.00006464,"ts":"1707220636","ci":"cid-1"}}`))
	})
	got, err := c.PlaceLimit(context.Background(), req())
	if err != nil {
		t.Fatal(err)
	}
	if path != "/api/v3/market/place-bid" || sign == "" {
		t.Fatalf("path %q sign %q", path, sign)
	}
	if want := `{"sym":"btc_thb","amt":100,"rat":1546820.4,"typ":"limit","client_id":"cid-1"}`; body != want {
		t.Fatalf("body = %s\nwant   %s", body, want)
	}
	if got.OrderID != "123" || !got.Fee.Equal(decimal.RequireFromString("0.25")) {
		t.Fatalf("placed = %+v", got)
	}
}

func TestPlaceLimitSendsAskForSells(t *testing.T) {
	var path, body string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path, body = r.URL.Path, string(b)
		w.Write([]byte(`{"error":0,"result":{"id":"124","typ":"limit","amt":0.00006464,"rat":1546820.4,"fee":0.25,"cre":0,"rec":99.75,"ts":"1707220636","ci":"cid-1"}}`))
	})
	r := req()
	r.Side, r.Amount = domain.Sell, decimal.RequireFromString("0.00006464")
	got, err := c.PlaceLimit(context.Background(), r)
	if err != nil || got.OrderID != "124" {
		t.Fatalf("placed = %+v, err = %v", got, err)
	}
	if path != "/api/v3/market/place-ask" {
		t.Fatalf("path %q", path)
	}
	if want := `{"sym":"btc_thb","amt":0.00006464,"rat":1546820.4,"typ":"limit","client_id":"cid-1"}`; body != want {
		t.Fatalf("body = %s\nwant   %s", body, want)
	}
}

func TestPlaceLimitRefusalIsDefiniteNotUncertain(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"error":18}`)) })
	_, err := c.PlaceLimit(context.Background(), req())
	var xe *domain.ExchangeError
	if !errors.As(err, &xe) || xe.Code != "bitkub_18" || errors.Is(err, domain.ErrUncertain) {
		t.Fatalf("err = %v", err)
	}
}

func TestPlaceLimitUncertainWhenTheOrderMayExist(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"connection dropped": func(w http.ResponseWriter, r *http.Request) { conn, _, _ := w.(http.Hijacker).Hijack(); conn.Close() },
		"500":                func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) },
		"200 without an id":  func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"error":0,"result":{}}`)) },
		"200 not json":       func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`ok`)) },
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := newTestClient(t, h).PlaceLimit(context.Background(), req()); !errors.Is(err, domain.ErrUncertain) {
				t.Fatalf("err = %v, want ErrUncertain", err)
			}
		})
	}
}

func TestPlaceLimitRefusesWhatItCannotSendYet(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { t.Error("must not call Bitkub") })
	r := req()
	r.Side = "short"
	if _, err := c.PlaceLimit(context.Background(), r); err == nil || errors.Is(err, domain.ErrUncertain) {
		t.Fatalf("unknown side: %v", err)
	}
	r = req()
	r.ClientID = ""
	if _, err := c.PlaceLimit(context.Background(), r); err == nil { // idempotency needs a client ID (Principle VII)
		t.Fatal("an order without a client ID was accepted")
	}
	r = req()
	r.Rate = decimal.Zero // rat 0 means a market order on Bitkub; the MVP is limit only
	if _, err := c.PlaceLimit(context.Background(), r); err == nil {
		t.Fatal("a zero rate (market order) was accepted")
	}
}
