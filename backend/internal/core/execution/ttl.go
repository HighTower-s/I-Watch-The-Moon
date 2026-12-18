package execution

import (
	"context"
	"time"

	"moon/internal/domain"
)

// startTTL schedules the client-side cancel of an open buy after Config.OrderTTL (FR-020). Dry runs never get
// here. A restart loses the timer; reconciliation covers that case.
func (s *Service) startTTL(attemptID, coin, orderID string) {
	s.Clock.AfterFunc(s.Cfg.OrderTTL, func() {
		s.wg.Add(1)
		defer s.wg.Done()
		s.expire(attemptID, coin, orderID)
	})
}

// expire cancels the order, then reads it back to learn what really happened: it may have filled before the
// cancel arrived, and a cancelled order keeps whatever part of it filled. If it cannot read the order it changes
// nothing, so the attempt stays open for reconciliation.
func (s *Service) expire(attemptID, coin, orderID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = s.Ex.Cancel(ctx, coin, domain.Buy, orderID) // a refusal usually means it already filled; OrderInfo tells
	info, err := s.Ex.OrderInfo(ctx, coin, domain.Buy, orderID)
	if err != nil || info.Status == domain.StatusOpen {
		return
	}
	if info.ID == "" {
		info.ID = orderID
	}
	_ = s.applyInfo(ctx, attemptID, info)
}
