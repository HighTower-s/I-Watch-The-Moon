package execution

import (
	"context"
	"errors"

	"moon/internal/domain"
)

// ErrNotAbandonable: the attempt does not exist or is not `unknown`.
var ErrNotAbandonable = errors.New("only an unknown attempt can be abandoned")

// ReasonUserAbandoned is stored as the reject reason of an abandoned attempt, so history shows who closed it.
const ReasonUserAbandoned = "user_abandoned"

// Abandon closes an `unknown` attempt after the user confirmed in Thai that Bitkub has no such order
// (data-model.md, unknown -> abandoned). It releases its budget reservation (risk.Spent counts abandoned as zero)
// and unblocks buys. If the order later shows up, reconciliation sets Bitkub's status and records
// appeared_after_abandon.
func (s *Service) Abandon(ctx context.Context, attemptID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	atts, err := s.Store.NonTerminal(ctx)
	if err != nil {
		return err
	}
	for _, a := range atts {
		if a.ID == attemptID && a.Status == domain.StatusUnknown {
			return s.Store.UpdateAttempt(ctx, a.ID, domain.StatusAbandoned, "", ReasonUserAbandoned)
		}
	}
	return ErrNotAbandonable
}
