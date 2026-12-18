package bitkub

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"moon/internal/domain"
)

func TestCancelSendsSymIDAndSide(t *testing.T) {
	var path, body string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path, body = r.URL.Path, string(b)
		w.Write([]byte(`{"error":0}`))
	})
	if err := c.Cancel(context.Background(), "BTC", domain.Sell, "123"); err != nil {
		t.Fatal(err)
	}
	if path != "/api/v3/market/cancel-order" || body != `{"sym":"btc_thb","id":"123","sd":"sell"}` {
		t.Fatalf("path %q body %s", path, body)
	}
}

func TestCancelRefusalIsBitkubError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"error":21}`)) })
	var xe *domain.ExchangeError
	if err := c.Cancel(context.Background(), "BTC", domain.Buy, "123"); !errors.As(err, &xe) || xe.Code != "bitkub_21" {
		t.Fatalf("err = %v", err)
	}
}
