package risk

import (
	"context"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

var one = decimal.NewFromInt(1)

// liveSince returns the live (not dry-run) attempts created at or after since; zero since means all.
// "Session" budget and order counts only cover attempts made since connect.
func liveSince(ctx context.Context, st domain.Store, since time.Time) ([]domain.Attempt, error) {
	all, err := st.Attempts(ctx, 0, time.Time{})
	if err != nil {
		return nil, err
	}
	var out []domain.Attempt
	for _, a := range all {
		if !a.DryRun && (since.IsZero() || !a.CreatedAt.Before(since)) {
			out = append(out, a)
		}
	}
	return out, nil
}

// Spent is Session.spent_thb (data-model.md): for a live buy, filled value + fee on it + (unfilled remainder +
// estimated fee) while the attempt can still fill (submitting, open, partially_filled, unknown); after a cancel
// only the filled part remains. A filled buy with no recorded fill counts in full, so missing data never frees
// budget (Principle II). Sells, dry runs, abandoned, rejected and failed attempts count zero.
func Spent(ctx context.Context, st domain.Store, feeRate decimal.Decimal, since time.Time) (decimal.Decimal, error) {
	as, err := liveSince(ctx, st, since)
	if err != nil {
		return decimal.Zero, err
	}
	withFee := one.Add(feeRate)
	total := decimal.Zero
	for _, a := range as {
		if a.Side != domain.Buy {
			continue
		}
		switch a.Status {
		case domain.StatusSubmitting, domain.StatusOpen, domain.StatusPartiallyFilled, domain.StatusUnknown:
			total = total.Add(a.AmountTHB.Mul(withFee))
		case domain.StatusFilled, domain.StatusCancelled:
			fills, err := st.Fills(ctx, a.ID)
			if err != nil {
				return decimal.Zero, err
			}
			filled := decimal.Zero
			for _, f := range fills {
				filled = filled.Add(f.Quantity.Mul(f.Price))
			}
			if a.Status == domain.StatusFilled && filled.IsZero() {
				filled = a.AmountTHB
			}
			total = total.Add(filled.Mul(withFee))
		}
	}
	return total, nil
}

// OrdersPlaced is Session.orders_placed: attempts that were or may have been sent to Bitkub (submitting, open,
// partially_filled, filled, cancelled, unknown) since the session began. Guard rejections, failures, abandoned
// attempts and dry runs are not counted.
func OrdersPlaced(ctx context.Context, st domain.Store, since time.Time) (int, error) {
	as, err := liveSince(ctx, st, since)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, a := range as {
		switch a.Status {
		case domain.StatusSubmitting, domain.StatusOpen, domain.StatusPartiallyFilled, domain.StatusFilled,
			domain.StatusCancelled, domain.StatusUnknown:
			n++
		}
	}
	return n, nil
}
