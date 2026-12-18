package risk

import (
	"context"
	"errors"
	"testing"
	"time"

	"moon/internal/domain"
	"moon/internal/testutil"
)

func TestRecordStoresEveryResultUnderTheAttempt(t *testing.T) {
	s := testutil.NewFakeStore()
	rs := []domain.RiskResult{
		{Check: domain.CheckKillSwitch, Passed: true, Detail: "off", CreatedAt: time.Now()},
		{Check: domain.CheckBudget, Passed: false, Detail: "over", CreatedAt: time.Now()},
	}
	if err := Record(context.Background(), s, "attempt-1", rs); err != nil {
		t.Fatal(err)
	}
	got := s.Risk["attempt-1"]
	if len(got) != 2 || got[0].AttemptID != "attempt-1" || got[1].AttemptID != "attempt-1" || got[1].Passed {
		t.Fatalf("stored %+v", got)
	}
	if rs[0].AttemptID != "" {
		t.Fatal("Record must not mutate the caller's slice")
	}
}

func TestRecordReportsStoreErrors(t *testing.T) {
	s := testutil.NewFakeStore()
	s.Err["SaveRiskResults"] = errors.New("disk")
	if err := Record(context.Background(), s, "a", []domain.RiskResult{{Check: domain.CheckBudget}}); err == nil {
		t.Fatal("error swallowed: a guard result must never be silently lost (Principle XIII)")
	}
}
