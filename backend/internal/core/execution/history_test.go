package execution

import (
	"context"
	"testing"

	"moon/internal/domain"
)

func TestRejectedConfirmIsStoredWithReasonAndNoBitkubID(t *testing.T) {
	e := newEnv(t)
	e.sess.Kill = true
	r := e.place()
	a := e.attempt(r.AttemptID)
	if a.Status != domain.StatusRejected || a.RejectReason != string(domain.CheckKillSwitch) || a.BitkubOrderID != "" {
		t.Fatalf("attempt = %+v", a)
	}
	if len(e.store.Risk[a.ID]) == 0 {
		t.Fatal("guard results not stored with the rejected attempt")
	}
}

func TestDryRunAttemptIsMarked(t *testing.T) {
	e := newEnv(t)
	e.sess.Dry = true
	a := e.attempt(e.place().AttemptID)
	if !a.DryRun || a.Status != domain.StatusSimulated || len(e.ex.Placed) != 0 {
		t.Fatalf("attempt = %+v, placed %d", a, len(e.ex.Placed))
	}
}

func TestPreviewLeavesNoRecord(t *testing.T) {
	e := newEnv(t)
	if _, err := e.svc.Preview(context.Background(), Request{Coin: "BTC", AmountTHB: d("100")}); err != nil {
		t.Fatal(err)
	}
	if len(e.store.AttemptList) != 0 || len(e.store.Risk) != 0 {
		t.Fatalf("preview stored %d attempts, %d risk sets", len(e.store.AttemptList), len(e.store.Risk))
	}
}
