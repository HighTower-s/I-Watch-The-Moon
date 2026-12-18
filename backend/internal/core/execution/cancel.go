package execution

import (
	"context"

	"moon/internal/domain"
)

// Cancel cancels one Bitkub order and records what Bitkub then reports for it (FR-011). It works while the kill
// switch is on (FR-012); in dry run it calls nothing and answers simulated. A refused cancel (often bitkub_21:
// it already filled) is returned as is.
func (s *Service) Cancel(ctx context.Context, coin string, side domain.Side, orderID string) (domain.Status, error) {
	if s.Session.DryRun() {
		return domain.StatusSimulated, nil
	}
	if err := s.Ex.Cancel(ctx, coin, side, orderID); err != nil {
		return "", err
	}
	info, err := s.Ex.OrderInfo(ctx, coin, side, orderID)
	if err != nil {
		return domain.StatusCancelled, nil // Bitkub accepted the cancel; reconciliation records any fill before it
	}
	if info.ID == "" {
		info.ID = orderID
	}
	if atts, err := s.Store.NonTerminal(ctx); err == nil {
		for _, a := range atts {
			if a.BitkubOrderID == orderID {
				_ = s.ApplyInfo(ctx, a.ID, info) // a failed write is left for reconciliation; the cancel itself happened
			}
		}
	}
	return info.Status, nil
}
