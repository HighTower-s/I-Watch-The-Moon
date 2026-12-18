package main

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"moon/internal/adapters/bitkub"
	"moon/internal/adapters/httpapi"
	"moon/internal/adapters/sqlite"
	"moon/internal/config"
	"moon/internal/secret"
)

// Unusual values, so any copy of them is found by a plain substring search.
const (
	leakKey    = "KEY-zq81LeakCanaryKey0001"
	leakSecret = "SECRET-xv93LeakCanarySecret0002"
)

// fakeBitkub answers every endpoint the app uses, records every request, and refuses orders (error 18) so the
// refusal path runs too.
func fakeBitkub(t *testing.T, seen *bytes.Buffer, mu *sync.Mutex) *httptest.Server {
	fixture := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("..", "..", "internal", "adapters", "bitkub", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		// The key is meant to reach Bitkub in X-BTK-APIKEY; record everything else.
		h := r.Header.Clone()
		h.Del("X-BTK-APIKEY")
		fmt.Fprintf(seen, "%s %s %v %s\n", r.Method, r.URL, h, b)
		mu.Unlock()
		switch r.URL.Path {
		case "/api/v3/servertime":
			fmt.Fprint(w, time.Now().UnixMilli())
		case "/api/v4/wallet/balances":
			w.Write(fixture("balances_v4.json"))
		case "/api/v3/market/symbols":
			w.Write(fixture("symbols_sample.json"))
		case "/api/v3/market/asks":
			w.Write(fixture("asks_btc_thb.json"))
		case "/api/v3/market/bids":
			w.Write(fixture("bids_btc_thb.json"))
		case "/api/v3/market/ticker":
			w.Write(fixture("ticker_btc_thb.json"))
		case "/api/v3/market/my-open-orders":
			w.Write([]byte(`{"error":0,"result":[{"id":"9001","side":"sell","rate":"1500000","amount":"0.001","fee":"0","client_id":"","ts":1797613984697}]}`))
		case "/api/v3/market/my-order-history":
			w.Write([]byte(`{"error":0,"result":[],"pagination":{}}`))
		default: // place, cancel, order-info: refused
			w.Write([]byte(`{"error":18}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestNoSecretLeaks runs a whole session (connect, every read, preview, confirm, cancel, reconcile, kill switch,
// disconnect) through the real wiring, SQLite and Bitkub client, then searches logs, the database files, every
// HTTP response and everything sent to Bitkub except the key header for the key and the secret (T065, Principle XI).
func TestNoSecretLeaks(t *testing.T) {
	var seen, logs bytes.Buffer
	var mu sync.Mutex
	bk := fakeBitkub(t, &seen, &mu)

	dir := t.TempDir()
	store, err := sqlite.Open(filepath.Join(dir, "moon.db"), systemClock{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{FeeRate: d("0.0025"), FreshnessLimit: time.Hour, OrderTTL: time.Hour, PreviewTTL: time.Minute,
		ReconcileInterval: 20 * time.Millisecond, ReconcileMaxAge: time.Hour, MaxSpreadPct: d("100"), MinQuoteVolumeTHB: d("0"),
		Listen: "127.0.0.1:8787"}
	var holder *httpapi.Holder
	spent, placed := sessionFuncs(store, cfg, func() time.Time { return holder.ConnectedAt() })
	if holder, err = httpapi.NewHolder(spent, placed); err != nil {
		t.Fatal(err)
	}
	srv := newServer(cfg, store, holder, bitkub.New(bk.URL, bk.Client()), systemClock{})
	log := slog.New(secret.NewHandler(&logs, slog.LevelDebug))

	var responses bytes.Buffer
	call := func(method, path, body string) {
		w := httptest.NewRecorder()
		srv.Routes().ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		fmt.Fprintf(&responses, "%s %s -> %d %v %s\n", method, path, w.Code, w.Header(), w.Body)
		log.Info("request", "method", method, "path", path, "status", w.Code, "holder", holder, "server", srv)
	}

	call("POST", "/api/connect", fmt.Sprintf(`{"api_key":%q,"api_secret":%q,"no_withdraw_confirmed":true,"budget_thb":"1000","per_order_max_thb":"500","max_orders":5,"dry_run":false}`, leakKey, leakSecret))
	time.Sleep(100 * time.Millisecond) // a few reconciliation runs
	for _, p := range []string{"/api/state", "/api/balances", "/api/symbols", "/api/orders/open", "/api/history", "/api/mismatches"} {
		call("GET", p, "")
	}
	confirmLast := func() { // confirm the preview just made: the buy is refused by the guard, the sell by Bitkub
		r := responses.String()
		if i := strings.LastIndex(r, `"preview_id":"`); i >= 0 {
			id := r[i+len(`"preview_id":"`):]
			call("POST", "/api/orders", fmt.Sprintf(`{"preview_id":%q}`, id[:strings.Index(id, `"`)]))
		}
	}
	call("POST", "/api/preview", `{"coin":"BTC","side":"buy","amount_thb":"100"}`)
	confirmLast()
	call("POST", "/api/preview", `{"coin":"BTC","side":"sell","all":true}`)
	confirmLast()
	call("POST", "/api/orders/9001/cancel", "")
	call("POST", "/api/kill-switch", `{"on":true}`)
	call("GET", "/api/history", "")
	call("POST", "/api/disconnect", "")
	log.Error("failure", "err", fmt.Errorf("wrapped: %v", holder), "api_secret", leakSecret, "key", leakKey)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(responses.String(), `"connected":true`) || !strings.Contains(seen.String(), "place-ask") {
		t.Fatalf("the session never connected or never sent an order, so the test proves nothing:\n%s", responses.String())
	}
	places := map[string]string{"HTTP responses": responses.String(), "logs": logs.String(), "requests to Bitkub": seen.String()}
	files, _ := filepath.Glob(filepath.Join(dir, "moon.db*")) // the database, its WAL and shared-memory files
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		places[filepath.Base(f)] = string(b)
	}
	for where, text := range places {
		for _, s := range []string{leakKey, leakSecret} {
			if strings.Contains(text, s) {
				t.Errorf("%s contain %q", where, s[:8])
			}
		}
	}
}
