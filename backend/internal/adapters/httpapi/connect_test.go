package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
	"moon/internal/secret"
)

type fakeBalances struct {
	list []domain.Balance
	err  error
	n    int
}

func (f *fakeBalances) Balances(context.Context) ([]domain.Balance, error) {
	f.n++
	return f.list, f.err
}

type rig struct {
	srv   *Server
	h     *Holder
	bal   *fakeBalances
	creds []string // "key|secret" at each SetCreds call
}

func newRig(t *testing.T) *rig {
	t.Helper()
	h, err := NewHolder(func() decimal.Decimal { return decimal.Zero }, func() int { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{h: h, bal: &fakeBalances{list: []domain.Balance{{Currency: "THB", Available: d("10.5"), Reserved: d("1"), Total: d("11.5")}}}}
	r.srv = &Server{Holder: h, Balances: r.bal, SetCreds: func(k, s secret.Secret) { r.creds = append(r.creds, k.Reveal()+"|"+s.Reveal()) }}
	return r
}

func (r *rig) call(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	w := httptest.NewRecorder()
	r.srv.Routes().ServeHTTP(w, req)
	return w
}

func connectBody(mod func(m map[string]any)) string {
	m := map[string]any{"api_key": apiKey, "api_secret": apiSecret, "no_withdraw_confirmed": true,
		"budget_thb": "1000", "per_order_max_thb": "200", "max_orders": 5, "dry_run": true}
	if mod != nil {
		mod(m)
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func errCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var b map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil || b["message_th"] == "" {
		t.Fatalf("not an error body with Thai text: %s", w.Body)
	}
	return b["code"]
}

func noLeak(t *testing.T, what string, w *httptest.ResponseRecorder) {
	t.Helper()
	body := w.Body.String()
	for _, s := range []string{apiKey, apiSecret} {
		if strings.Contains(body, s) {
			t.Fatalf("%s response echoed a credential: %s", what, body)
		}
	}
}

func TestConnectSuccess(t *testing.T) {
	r := newRig(t)
	w := r.call("POST", "/api/connect", connectBody(nil))
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	noLeak(t, "connect", w)
	var got struct {
		Connected bool `json:"connected"`
		Balances  []struct{ Currency, Available, Reserved, Total string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || !got.Connected || len(got.Balances) != 1 ||
		got.Balances[0].Currency != "THB" || got.Balances[0].Available != "10.5" {
		t.Fatalf("body = %s (%v)", w.Body, err)
	}
	if !r.h.Connected() || !r.h.Budget().Equal(d("1000")) || !r.h.DryRun() || r.h.MaxOrders() != 5 {
		t.Fatal("session not started with the given limits")
	}
	if k, s := r.h.Credentials(); k.Reveal() != apiKey || s.Reveal() != apiSecret {
		t.Fatal("credentials not held in memory")
	}
}

func TestConnectRefusals(t *testing.T) {
	tests := []struct {
		name string
		body string
		code string
	}{
		{"no withdraw tick missing", connectBody(func(m map[string]any) { delete(m, "no_withdraw_confirmed") }), "no_withdraw_unconfirmed"},
		{"no withdraw tick false", connectBody(func(m map[string]any) { m["no_withdraw_confirmed"] = false }), "no_withdraw_unconfirmed"},
		{"budget zero", connectBody(func(m map[string]any) { m["budget_thb"] = "0" }), "invalid_session"},
		{"budget negative", connectBody(func(m map[string]any) { m["budget_thb"] = "-1" }), "invalid_session"},
		{"per order zero", connectBody(func(m map[string]any) { m["per_order_max_thb"] = "0" }), "invalid_session"},
		{"max orders zero", connectBody(func(m map[string]any) { m["max_orders"] = 0 }), "invalid_session"},
		{"budget missing", connectBody(func(m map[string]any) { delete(m, "budget_thb") }), "invalid_session"},
		{"empty key", connectBody(func(m map[string]any) { m["api_key"] = "" }), "bad_request"},
		{"empty secret", connectBody(func(m map[string]any) { m["api_secret"] = "" }), "bad_request"},
		{"unknown field", connectBody(func(m map[string]any) { m["extra"] = 1 }), "bad_request"},
		{"not json", "api_key=" + apiKey, "bad_request"},
		{"empty body", "", "bad_request"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			w := r.call("POST", "/api/connect", tc.body)
			if w.Code != 400 || errCode(t, w) != tc.code {
				t.Fatalf("status %d body %s, want 400 %s", w.Code, w.Body, tc.code)
			}
			noLeak(t, tc.name, w)
			if r.h.Connected() || r.bal.n != 0 || len(r.creds) != 0 {
				t.Fatalf("a refused request must not verify or set credentials (connected=%v calls=%d creds=%v)", r.h.Connected(), r.bal.n, r.creds)
			}
		})
	}
}

func TestConnectRefusesWhenVerificationFails(t *testing.T) {
	for name, tc := range map[string]struct {
		err    error
		status int
		code   string
	}{
		"bad key":      {&domain.ExchangeError{Code: "bitkub_3"}, 400, "bitkub_3"},
		"ip":           {&domain.ExchangeError{Code: "bitkub_5"}, 400, "bitkub_5"},
		"bad sign":     {&domain.ExchangeError{Code: "bitkub_6"}, 400, "bitkub_6"},
		"permission":   {&domain.ExchangeError{Code: "bitkub_A1001-CW"}, 400, "bitkub_A1001-CW"},
		"rate limited": {&domain.ExchangeError{Code: "rate_limited"}, 429, "rate_limited"},
		"network":      {errors.New("dial tcp: " + apiSecret), 502, "verify_failed"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.bal.err = tc.err
			w := r.call("POST", "/api/connect", connectBody(nil))
			if w.Code != tc.status || errCode(t, w) != tc.code {
				t.Fatalf("status %d body %s, want %d %s", w.Code, w.Body, tc.status, tc.code)
			}
			noLeak(t, name, w)
			if r.h.Connected() {
				t.Fatal("connected despite failed verification")
			}
			if n := len(r.creds); n != 2 || r.creds[1] != "|" {
				t.Fatalf("credentials must be cleared after a failed verification: %v", r.creds)
			}
		})
	}
}

func TestConnectWhileConnectedIsRefused(t *testing.T) {
	r := newRig(t)
	r.call("POST", "/api/connect", connectBody(nil))
	w := r.call("POST", "/api/connect", connectBody(func(m map[string]any) { m["budget_thb"] = "999999" }))
	if w.Code != 409 || errCode(t, w) != "already_connected" || !r.h.Budget().Equal(d("1000")) {
		t.Fatalf("status %d body %s budget %s", w.Code, w.Body, r.h.Budget())
	}
}

func TestDisconnect(t *testing.T) {
	r := newRig(t)
	r.call("POST", "/api/connect", connectBody(nil))
	for i := 0; i < 2; i++ { // the second call is already disconnected and still returns 200
		w := r.call("POST", "/api/disconnect", "")
		if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"connected":false}` {
			t.Fatalf("call %d: %d %s", i, w.Code, w.Body)
		}
	}
	if k, s := r.h.Credentials(); r.h.Connected() || k.IsSet() || s.IsSet() || r.creds[len(r.creds)-1] != "|" {
		t.Fatal("disconnect must drop credentials everywhere")
	}
}

func TestStateWorksBeforeConnectAndHidesSecrets(t *testing.T) {
	r := newRig(t)
	w := r.call("GET", "/api/state", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"connected":false`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	r.call("POST", "/api/connect", connectBody(nil))
	w = r.call("GET", "/api/state", "")
	noLeak(t, "state", w)
	if strings.Contains(w.Body.String(), r.h.PageToken()) || !strings.Contains(w.Body.String(), `"budget_thb":"1000"`) {
		t.Fatalf("state = %s", w.Body)
	}
}

func TestBalancesEndpoint(t *testing.T) {
	r := newRig(t)
	r.call("POST", "/api/connect", connectBody(nil))
	r.bal.list = []domain.Balance{{Currency: "BTC", Available: d("0.001"), Reserved: d("0"), Total: d("0.001")}}
	w := r.call("GET", "/api/balances", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"available":"0.001"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	r.bal.err = &domain.ExchangeError{Code: "bitkub_90"}
	if w := r.call("GET", "/api/balances", ""); w.Code != 400 || errCode(t, w) != "bitkub_90" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

// Full stack: guard + routes + index, as main wires it.
func TestHandlerStack(t *testing.T) {
	r := newRig(t)
	fsys := fstest.MapFS{"index.html": {Data: []byte(TokenPlaceholder)}}
	h := r.srv.Handler(fsys, "127.0.0.1:8787")
	do := func(method, path, body, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host = "127.0.0.1:8787"
		if method == "POST" {
			req.Header.Set("Origin", "http://127.0.0.1:8787")
			req.Header.Set("X-Moon-Token", token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	if w := do("POST", "/api/connect", connectBody(nil), "wrong"); w.Code != 403 || r.h.Connected() {
		t.Fatalf("bad token reached the handler: %d", w.Code)
	}
	page := do("GET", "/", "", "")
	token := strings.TrimSpace(page.Body.String())
	if token != r.h.PageToken() {
		t.Fatalf("index token %q is not the holder's", token)
	}
	if w := do("POST", "/api/connect", connectBody(nil), token); w.Code != 200 {
		t.Fatalf("connect with token: %d %s", w.Code, w.Body)
	}
}
