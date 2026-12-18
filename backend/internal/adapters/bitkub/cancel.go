package bitkub

import (
	"context"
	"encoding/json"

	"moon/internal/domain"
)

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
