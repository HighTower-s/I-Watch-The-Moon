package execution

import (
	"context"
	"errors"
	"testing"

	"moon/internal/core/risk"
	"moon/internal/domain"
)

func TestOnlyUnknownCanBeAbandoned(t *testing.T) {
	e := newEnv(t)
	openAttempt(e) // attempt-1 is open
	if err := e.svc.Abandon(context.Background(), "attempt-1"); !errors.Is(err, ErrNotAbandonable) {
		t.Fatalf("open attempt: err = %v", err)
	}
	if err := e.svc.Abandon(context.Background(), "nope"); !errors.Is(err, ErrNotAbandonable) {
		t.Fatalf("missing attempt: err = %v", err)
	}
}

func TestAbandonReleasesBudgetAndIsRecorded(t *testing.T) {
	e := newEnv(t)
	e.ex.Err["PlaceLimit"] = domain.ErrUncertain
	e.ex.Err["OpenOrders"] = errors.New("down") // recovery cannot look, so the attempt stays unknown
	if r := e.place(); r.Status != domain.StatusUnknown {
		t.Fatalf("setup: %+v", r)
	}
	ctx := context.Background()
	before, _ := risk.Spent(ctx, e.store, e.svc.Cfg.FeeRate, start)
	if !before.IsPositive() {
		t.Fatal("an unknown buy must reserve budget")
	}
	if err := e.svc.Abandon(ctx, "attempt-1"); err != nil {
		t.Fatal(err)
	}
	a := e.attempt("attempt-1")
	if a.Status != domain.StatusAbandoned || a.RejectReason != ReasonUserAbandoned {
		t.Fatalf("attempt = %+v", a)
	}
	if after, _ := risk.Spent(ctx, e.store, e.svc.Cfg.FeeRate, start); !after.IsZero() {
		t.Fatalf("spent after abandon = %s", after)
	}
}
