package testutil

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

func TestFakeStoreFillsAndNonTerminal(t *testing.T) {
	s, ctx := NewFakeStore(), context.Background()
	_ = s.SaveAttempt(ctx, domain.Attempt{ID: "a", Status: domain.StatusOpen})
	_ = s.SaveAttempt(ctx, domain.Attempt{ID: "b", Status: domain.StatusFilled})
	_ = s.SaveFill(ctx, domain.Fill{ID: "f1", AttemptID: "a", Quantity: decimal.NewFromInt(1)})
	_ = s.SaveFill(ctx, domain.Fill{ID: "f2", AttemptID: "b", Quantity: decimal.NewFromInt(1)})
	if f, err := s.Fills(ctx, "a"); err != nil || len(f) != 1 || f[0].ID != "f1" {
		t.Fatalf("fills %v %v", f, err)
	}
	if n, err := s.NonTerminal(ctx); err != nil || len(n) != 1 || n[0].ID != "a" {
		t.Fatalf("nonterminal %v %v", n, err)
	}
	s.Err["Fills"], s.Err["NonTerminal"] = context.Canceled, context.Canceled
	if _, err := s.Fills(ctx, "a"); err == nil {
		t.Fatal("injected error ignored")
	}
	if _, err := s.NonTerminal(ctx); err == nil {
		t.Fatal("injected error ignored")
	}
}
