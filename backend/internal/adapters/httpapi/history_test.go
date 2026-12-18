package httpapi

import (
	"context"
	"testing"
	"time"

	"moon/internal/domain"
	"moon/internal/testutil"
)

func TestHistoryListsAttemptsWithRiskAndThaiReason(t *testing.T) {
	r := newRig(t)
	st := testutil.NewFakeStore()
	r.srv.Store = st
	t0 := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	ctx := context.Background()
	_ = st.SaveAttempt(ctx, domain.Attempt{ID: "a1", CreatedAt: t0, Coin: "BTC", Side: domain.Buy, AmountTHB: d("100"), Price: d("10"),
		Status: domain.StatusRejected, RejectReason: "budget"})
	_ = st.SaveRiskResults(ctx, "a1", []domain.RiskResult{{Check: domain.CheckBudget, Passed: false, Detail: "over"}})
	_ = st.SaveAttempt(ctx, domain.Attempt{ID: "a2", CreatedAt: t0.Add(time.Minute), Coin: "BTC", Side: domain.Sell, AmountCoin: d("0.1"), Price: d("10"),
		Status: domain.StatusOpen, BitkubOrderID: "9"})

	w := r.call("GET", "/api/history?limit=10", "")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	as := body(t, w)["attempts"].([]any)
	if len(as) != 2 {
		t.Fatalf("attempts = %v", as)
	}
	newest, rej := as[0].(map[string]any), as[1].(map[string]any)
	if newest["id"] != "a2" || newest["bitkub_order_id"] != "9" || newest["amount_coin"] != "0.1" {
		t.Fatalf("newest = %v", newest)
	}
	rk := rej["risk"].([]any)[0].(map[string]any)
	if rej["code"] != "budget" || rej["message_th"] == "" || rej["bitkub_order_id"] != nil || rk["message_th"] == "" {
		t.Fatalf("rejected = %v", rej)
	}
	for _, q := range []string{"?limit=0", "?limit=201", "?limit=x", "?before=yesterday"} {
		if w := r.call("GET", "/api/history"+q, ""); w.Code != 400 {
			t.Fatalf("%s: %d", q, w.Code)
		}
	}
}
