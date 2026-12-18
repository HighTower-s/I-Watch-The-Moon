package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/core/execution"
	"moon/internal/domain"
	"moon/internal/secret"
)

type fakeTrader struct {
	prev     execution.Preview
	prevErr  error
	res      execution.Result
	placeErr error
	reqs     []execution.Request
	prices   []decimal.Decimal
	places   int
}

func (f *fakeTrader) Preview(_ context.Context, r execution.Request) (execution.Preview, error) {
	f.reqs = append(f.reqs, r)
	return f.prev, f.prevErr
}

func (f *fakeTrader) Place(_ context.Context, r execution.Request, p decimal.Decimal) (execution.Result, error) {
	f.places++
	f.reqs, f.prices = append(f.reqs, r), append(f.prices, p)
	return f.res, f.placeErr
}

type fakeSymbols struct {
	list []domain.Symbol
	err  error
}

func (f fakeSymbols) Symbols(context.Context) ([]domain.Symbol, error) { return f.list, f.err }

type orderRig struct {
	*rig
	tr  *fakeTrader
	now time.Time
}

func newOrderRig(t *testing.T) *orderRig {
	t.Helper()
	r := newRig(t)
	o := &orderRig{rig: r, now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	o.tr = &fakeTrader{
		prev: execution.Preview{Price: d("100"), AmountTHB: d("100"), EstCoin: d("1"), EstFeeTHB: d("0.25"), FetchedAt: o.now,
			Risk: []domain.RiskResult{{Check: domain.CheckBudget, Passed: true, Detail: "ok"}, {Check: domain.CheckBalance, Passed: false, Detail: "available THB 5"}}},
		res: execution.Result{AttemptID: "att-1", Status: domain.StatusOpen, BitkubOrderID: "777"},
	}
	r.srv.Trader = o.tr
	r.srv.Symbols = fakeSymbols{list: []domain.Symbol{
		{Sym: "eth_thb", MinQuoteSize: d("10"), Tradable: true}, {Sym: "btc_thb", MinQuoteSize: d("10"), Tradable: false}}}
	r.srv.PreviewTTL = 30 * time.Second
	r.srv.Now = func() time.Time { return o.now }
	return o
}

func body(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("not JSON: %s", w.Body)
	}
	return m
}

func (o *orderRig) preview() string {
	if !o.h.Connected() {
		if err := o.h.Connect(Params{Budget: d("1000"), PerOrderMax: d("500"), MaxOrders: 5}, secret.New("k"), secret.New("s"), o.now); err != nil {
			panic(err)
		}
	}
	w := o.call("POST", "/api/preview", `{"coin":"btc","side":"buy","amount_thb":"100"}`)
	var m struct {
		ID string `json:"preview_id"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &m) != nil {
		panic(w.Body.String())
	}
	return m.ID
}

func TestOrderRoutesAreAbsentWithoutATrader(t *testing.T) {
	r := newRig(t) // the gate: no order route until main wires one
	for _, p := range []string{"/api/preview", "/api/orders"} {
		if w := r.call("POST", p, `{}`); w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s answered %d with no trader", p, w.Code)
		}
	}
}

func TestPreviewReturnsPriceEstimatesAndGuardResults(t *testing.T) {
	o := newOrderRig(t)
	id := o.preview()
	if id == "" || len(id) < 32 {
		t.Fatalf("preview_id %q", id)
	}
	if got := o.tr.reqs[0]; got.Coin != "BTC" || !got.AmountTHB.Equal(d("100")) {
		t.Fatalf("request = %+v", got)
	}
	m := body(t, o.call("POST", "/api/preview", `{"coin":"BTC","side":"buy","amount_thb":100}`))
	if m["price"] != "100" || m["est_coin"] != "1" || m["est_fee_thb"] != "0.25" || m["price_fetched_at"] == "" || m["preview_id"] == id {
		t.Fatalf("preview = %v", m)
	}
	risk := m["risk"].([]any)
	if len(risk) != 2 {
		t.Fatalf("risk = %v", risk)
	}
	if f := risk[1].(map[string]any); f["check"] != "balance" || f["passed"] != false || f["message_th"] == "" {
		t.Fatalf("a failing check must carry Thai text: %v", f)
	}
}

func TestPreviewPassesSellsThrough(t *testing.T) {
	o := newOrderRig(t)
	o.preview()
	for _, b := range []string{`{"coin":"BTC","side":"sell","amount_coin":"0.1"}`, `{"coin":"BTC","side":"sell","all":true}`} {
		if w := o.call("POST", "/api/preview", b); w.Code != 200 {
			t.Fatalf("%s: %d %s", b, w.Code, w.Body)
		}
	}
	if r := o.tr.reqs[1]; r.Side != domain.Sell || !r.AmountCoin.Equal(d("0.1")) || r.All {
		t.Fatalf("amount sell = %+v", r)
	}
	if r := o.tr.reqs[2]; r.Side != domain.Sell || !r.All || !r.AmountCoin.IsZero() {
		t.Fatalf("all sell = %+v", r)
	}
}

func TestPreviewRefusesBadInputWithoutCallingTheTrader(t *testing.T) {
	for name, b := range map[string]string{
		"empty":         ``,
		"sell in THB":   `{"coin":"BTC","side":"sell","amount_thb":"100"}`,
		"sell both":     `{"coin":"BTC","side":"sell","amount_coin":"0.1","all":true}`,
		"sell nothing":  `{"coin":"BTC","side":"sell"}`,
		"sell negative": `{"coin":"BTC","side":"sell","amount_coin":"-0.1"}`,
		"buy with coin": `{"coin":"BTC","side":"buy","amount_thb":"100","amount_coin":"0.1"}`,
		"buy all":       `{"coin":"BTC","side":"buy","amount_thb":"100","all":true}`,
		"no side":       `{"coin":"BTC","amount_thb":"100"}`,
		"zero":          `{"coin":"BTC","side":"buy","amount_thb":"0"}`,
		"negative":      `{"coin":"BTC","side":"buy","amount_thb":"-5"}`,
		"not number":    `{"coin":"BTC","side":"buy","amount_thb":"abc"}`,
		"bad coin":      `{"coin":"BTC_THB","side":"buy","amount_thb":"100"}`,
		"no coin":       `{"coin":"","side":"buy","amount_thb":"100"}`,
		"extra":         `{"coin":"BTC","side":"buy","amount_thb":"100","rate":"1"}`,
	} {
		t.Run(name, func(t *testing.T) {
			o := newOrderRig(t)
			if w := o.call("POST", "/api/preview", b); w.Code != 400 || errCode(t, w) != "bad_request" || len(o.tr.reqs) != 0 {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
		})
	}
}

func TestKillSwitchBlocksPreviewAndConfirm(t *testing.T) {
	o := newOrderRig(t)
	id := o.preview()
	o.h.SetKillSwitch(true)
	n := len(o.tr.reqs)
	for _, c := range []struct{ path, b string }{
		{"/api/preview", `{"coin":"BTC","side":"buy","amount_thb":"100"}`},
		{"/api/orders", `{"preview_id":"` + id + `"}`},
	} {
		if w := o.call("POST", c.path, c.b); w.Code != 403 || errCode(t, w) != "kill_switch_on" {
			t.Fatalf("%s: %d %s", c.path, w.Code, w.Body)
		}
	}
	if len(o.tr.reqs) != n || o.tr.places != 0 {
		t.Fatal("the kill switch must stop the request before the trader")
	}
}

func TestPreviewKillSwitchErrorFromTheService(t *testing.T) {
	o := newOrderRig(t)
	o.tr.prevErr = execution.ErrKillSwitchOn
	if w := o.call("POST", "/api/preview", `{"coin":"BTC","side":"buy","amount_thb":"100"}`); w.Code != 403 || errCode(t, w) != "kill_switch_on" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestConfirmPlacesWithThePreviewedPrice(t *testing.T) {
	o := newOrderRig(t)
	id := o.preview()
	w := o.call("POST", "/api/orders", `{"preview_id":"`+id+`"}`)
	m := body(t, w)
	if w.Code != 200 || m["attempt_id"] != "att-1" || m["status"] != "open" || m["bitkub_order_id"] != "777" {
		t.Fatalf("%d %v", w.Code, m)
	}
	if o.tr.places != 1 || !o.tr.prices[0].Equal(d("100")) || o.tr.reqs[1].Coin != "BTC" || !o.tr.reqs[1].AmountTHB.Equal(d("100")) {
		t.Fatalf("place got %+v at %v", o.tr.reqs, o.tr.prices)
	}
}

func TestRepeatedConfirmReturnsTheFirstResult(t *testing.T) {
	o := newOrderRig(t)
	id := o.preview()
	first := o.call("POST", "/api/orders", `{"preview_id":"`+id+`"}`).Body.String()
	o.tr.res = execution.Result{AttemptID: "att-2", Status: domain.StatusOpen}
	second := o.call("POST", "/api/orders", `{"preview_id":"`+id+`"}`)
	if second.Code != 200 || second.Body.String() != first || o.tr.places != 1 {
		t.Fatalf("second %d %s, places %d", second.Code, second.Body, o.tr.places)
	}
}

func TestExpiredOrUnknownPreviewIsRefused(t *testing.T) {
	o := newOrderRig(t)
	id := o.preview()
	o.now = o.now.Add(31 * time.Second)
	for _, pid := range []string{id, "nope", ""} {
		if w := o.call("POST", "/api/orders", `{"preview_id":"`+pid+`"}`); w.Code != 400 || errCode(t, w) != "preview_expired" {
			t.Fatalf("%q: %d %s", pid, w.Code, w.Body)
		}
	}
	if o.tr.places != 0 {
		t.Fatal("placed from an expired preview")
	}
	if w := o.call("POST", "/api/orders", `{"preview_id":"x","extra":1}`); w.Code != 400 || errCode(t, w) != "bad_request" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestExpiryIsExactlyPreviewTTL(t *testing.T) {
	o := newOrderRig(t)
	id := o.preview()
	o.now = o.now.Add(30 * time.Second) // still valid at the limit
	if w := o.call("POST", "/api/orders", `{"preview_id":"`+id+`"}`); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestRejectedAndFailedResultsCarryTheirReason(t *testing.T) {
	o := newOrderRig(t)
	o.tr.res = execution.Result{AttemptID: "att-9", Status: domain.StatusRejected, Reason: "budget"}
	w := o.call("POST", "/api/orders", `{"preview_id":"`+o.preview()+`"}`)
	if m := body(t, w); w.Code != 403 || m["code"] != "budget" || m["attempt_id"] != "att-9" || m["message_th"] == "" || m["status"] != "rejected" {
		t.Fatalf("%d %v", w.Code, m)
	}
	o.tr.res = execution.Result{AttemptID: "att-10", Status: domain.StatusFailed, Reason: "bitkub_18"}
	w = o.call("POST", "/api/orders", `{"preview_id":"`+o.preview()+`"}`)
	if m := body(t, w); w.Code != 400 || m["code"] != "bitkub_18" || m["status"] != "failed" {
		t.Fatalf("%d %v", w.Code, m)
	}
	o.tr.res = execution.Result{AttemptID: "att-11", Status: domain.StatusUnknown, Reason: "uncertain"}
	w = o.call("POST", "/api/orders", `{"preview_id":"`+o.preview()+`"}`)
	if m := body(t, w); w.Code != 200 || m["status"] != "unknown" || m["message_th"] == "" {
		t.Fatalf("an uncertain order must say so in Thai: %d %v", w.Code, m)
	}
}

func TestPlaceErrorWithoutAResultIsNotCached(t *testing.T) {
	o := newOrderRig(t)
	id := o.preview()
	o.tr.res, o.tr.placeErr = execution.Result{}, errors.New("disk full: secret-ish detail")
	w := o.call("POST", "/api/orders", `{"preview_id":"`+id+`"}`)
	if w.Code != 500 || errCode(t, w) != "data_error" || strings.Contains(w.Body.String(), "disk") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	o.call("POST", "/api/orders", `{"preview_id":"`+id+`"}`)
	if o.tr.places != 2 {
		t.Fatalf("places = %d; nothing was sent the first time so a retry may run", o.tr.places)
	}
}

func TestSymbolsListsThbCoins(t *testing.T) {
	o := newOrderRig(t)
	w := o.call("GET", "/api/symbols", "")
	var out struct {
		Symbols []struct {
			Coin         string `json:"coin"`
			MinQuoteSize string `json:"min_quote_size"`
			Tradable     bool   `json:"tradable"`
		} `json:"symbols"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 || len(out.Symbols) != 2 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if s := out.Symbols[0]; s.Coin != "BTC" || s.MinQuoteSize != "10" || s.Tradable { // sorted by coin
		t.Fatalf("symbols = %+v", out.Symbols)
	}
	o.srv.Symbols = fakeSymbols{err: errors.New("down")}
	if w := o.call("GET", "/api/symbols", ""); w.Code != 502 {
		t.Fatalf("%d", w.Code)
	}
}
