package execution

import (
	"context"
	"errors"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

// recoverAttempt resolves an order whose send was uncertain (research D10). It never sends again: it marks the
// attempt unknown, then looks for the order by client ID in open orders, then in history. Not found anywhere
// leaves it unknown, which blocks buys until reconciliation or the user resolves it.
func (s *Service) recoverAttempt(ctx context.Context, at domain.Attempt) Result {
	res := Result{AttemptID: at.ID, Status: domain.StatusUnknown, Reason: "uncertain"}
	// If this fails the row stays `submitting`, which is just as blocking.
	_ = s.Store.UpdateAttempt(ctx, at.ID, domain.StatusUnknown, "", "uncertain")

	open, err := s.Ex.OpenOrders(ctx, at.Coin)
	if err != nil {
		return res
	}
	for _, o := range open {
		if o.ClientID == at.ID {
			if s.Store.UpdateAttempt(ctx, at.ID, domain.StatusOpen, o.ID, "") != nil {
				return Result{AttemptID: at.ID, Status: domain.StatusUnknown, BitkubOrderID: o.ID, Reason: "uncertain"}
			}
			s.startTTL(at.ID, at.Coin, at.Side, o.ID)
			return Result{AttemptID: at.ID, Status: domain.StatusOpen, BitkubOrderID: o.ID}
		}
	}

	hist, err := s.Ex.History(ctx, at.Coin, at.CreatedAt)
	if err != nil {
		return res
	}
	found, ok := MatchHistory(hist, at)
	if !ok {
		return res
	}
	res.BitkubOrderID = found.ID
	info, err := s.Ex.OrderInfo(ctx, at.Coin, at.Side, found.ID)
	if err != nil {
		_ = s.Store.UpdateAttempt(ctx, at.ID, domain.StatusUnknown, found.ID, "")
		return res
	}
	if err := s.ApplyInfo(ctx, at.ID, info); err != nil {
		return res
	}
	return Result{AttemptID: at.ID, Status: info.Status, BitkubOrderID: found.ID}
}

// MatchHistory finds our order by client ID, or (H4: history may omit it) by exactly one order with the same
// side, amount (THB for a buy, coin for a sell) and rate that closed after we sent.
func MatchHistory(hist []domain.ExchangeOrder, at domain.Attempt) (domain.ExchangeOrder, bool) {
	amt := at.AmountTHB
	if at.Side == domain.Sell {
		amt = at.AmountCoin
	}
	var byShape []domain.ExchangeOrder
	for _, o := range hist {
		switch {
		case o.ClientID == at.ID:
			return o, true
		case o.ClientID == "" && o.Side == at.Side && o.Amount.Equal(amt) && o.Rate.Equal(at.Price) && !o.Time.Before(at.CreatedAt):
			byShape = append(byShape, o)
		}
	}
	if len(byShape) == 1 {
		return byShape[0], true
	}
	return domain.ExchangeOrder{}, false
}

// ApplyInfo stores Bitkub's view of an order: any fill not yet recorded (quantity = filled THB / rate for a buy, the
// filled coin itself for a sell), then the
// status and Bitkub order ID. It is safe to call repeatedly. An order that is still open or partly filled keeps
// its TTL timer only if the caller starts one; ApplyInfo never does.
func (s *Service) ApplyInfo(ctx context.Context, attemptID string, info domain.ExchangeOrder) error {
	if info.Filled.IsPositive() && info.Rate.IsPositive() {
		old, err := s.Store.Fills(ctx, attemptID)
		if err != nil {
			return err
		}
		var qty, fee decimal.Decimal
		for _, f := range old {
			qty, fee = qty.Add(f.Quantity), fee.Add(f.FeeTHB)
		}
		filled := info.Filled.Div(info.Rate)
		if info.Side == domain.Sell {
			// shortcut: assumes order-info `filled` is in coin for sells (B6 swaps units); confirm with the T069 live sell.
			filled = info.Filled
		}
		if newQty := filled.Sub(qty); newQty.IsPositive() {
			newFee := decimal.Max(info.Fee.Sub(fee), decimal.Zero)
			f := domain.Fill{ID: s.id(), AttemptID: attemptID, Quantity: newQty, Price: info.Rate, FeeTHB: newFee, FilledAt: s.Clock.Now()}
			if err := s.Store.SaveFill(ctx, f); err != nil {
				return err
			}
		}
	}
	if info.Status == "" {
		return errors.New("order has no status")
	}
	return s.Store.UpdateAttempt(ctx, attemptID, info.Status, info.ID, "")
}
