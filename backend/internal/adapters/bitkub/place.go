package bitkub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

// PlaceLimit sends a limit buy (place-bid, `amt` = THB to spend) or sell (place-ask, `amt` = coin to sell); `rat` is
// the limit price, `client_id` our attempt ID (research B4, D10). Any outcome that leaves the order's existence
// unknown returns domain.ErrUncertain; the caller must then look the order up and never resend (Principle VII).
func (c *Client) PlaceLimit(ctx context.Context, r domain.PlaceRequest) (domain.Placed, error) {
	path := map[domain.Side]string{domain.Buy: "/api/v3/market/place-bid", domain.Sell: "/api/v3/market/place-ask"}[r.Side]
	switch {
	case path == "":
		return domain.Placed{}, fmt.Errorf("place: unknown side %q", r.Side)
	case r.ClientID == "":
		return domain.Placed{}, errors.New("place: a client ID is required for idempotency (Principle VII)")
	case !r.Amount.IsPositive() || !r.Rate.IsPositive(): // rat 0 would be a market order on Bitkub
		return domain.Placed{}, errors.New("place: amount and rate must be positive (limit orders only)")
	}
	body, err := placeBody(symbolOf(r.Coin), r.Amount, r.Rate, r.ClientID)
	if err != nil {
		return domain.Placed{}, err
	}
	data, err := c.post(ctx, grpPlace, path, body)
	if err != nil {
		return domain.Placed{}, err
	}
	var resp struct {
		Result struct {
			ID  string          `json:"id"`
			Fee decimal.Decimal `json:"fee"`
		} `json:"result"`
	}
	if json.Unmarshal(data, &resp) != nil || resp.Result.ID == "" {
		return domain.Placed{}, fmt.Errorf("%w: accepted but the response has no order id", domain.ErrUncertain)
	}
	return domain.Placed{OrderID: resp.Result.ID, Fee: resp.Result.Fee}, nil
}

// Cancel cancels an open order (research B5). A refusal such as error 21 means it cannot be cancelled (often
// because it already filled); the caller should then check OrderInfo.
func (c *Client) Cancel(ctx context.Context, coin string, side domain.Side, orderID string) error {
	body, err := json.Marshal(struct {
		Sym string `json:"sym"`
		ID  string `json:"id"`
		Sd  string `json:"sd"`
	}{symbolOf(coin), orderID, string(side)})
	if err != nil {
		return err
	}
	_, err = c.post(ctx, grpCancel, "/api/v3/market/cancel-order", body)
	return err
}

var _ domain.Exchange = (*Client)(nil)
