package bitkub

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

// BestAsk is the lowest sell price, the entry price for buys (Principle VIII, research D12).
func (c *Client) BestAsk(ctx context.Context, coin string) (domain.Quote, error) {
	return c.best(ctx, "/api/v3/market/asks", coin)
}

// BestBid is the highest buy price, the exit price for sells.
func (c *Client) BestBid(ctx context.Context, coin string) (domain.Quote, error) {
	return c.best(ctx, "/api/v3/market/bids", coin)
}

// best reads the top of one side of the book. FetchedAt is our own clock at receipt: the order's `timestamp`
// field is when that resting order was placed, which says nothing about how fresh the data is.
func (c *Client) best(ctx context.Context, path, coin string) (domain.Quote, error) {
	data, err := c.get(ctx, grpBook, path, map[string]string{"sym": symbolOf(coin), "lmt": "1"}, false)
	if err != nil {
		return domain.Quote{}, err
	}
	var resp struct {
		Result []struct {
			Price decimal.Decimal `json:"price"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &resp); err != nil || len(resp.Result) == 0 || !resp.Result[0].Price.IsPositive() {
		return domain.Quote{}, errors.New("order book: unexpected or empty response")
	}
	return domain.Quote{Price: resp.Result[0].Price, FetchedAt: c.now()}, nil
}
