package bitkub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

// maxHistoryPages bounds keyset pagination so a misbehaving cursor cannot loop forever.
const maxHistoryPages = 20

func side(s string) (domain.Side, error) {
	switch s {
	case "buy":
		return domain.Buy, nil
	case "sell":
		return domain.Sell, nil
	}
	return "", fmt.Errorf("unknown order side %q", s)
}

// OpenOrders lists open orders for one coin (research B6). `amount` is THB on a buy and coin on a sell; it is
// kept in that unit. The response does not say how much of an open order has filled, so Filled stays zero.
func (c *Client) OpenOrders(ctx context.Context, coin string) ([]domain.ExchangeOrder, error) {
	data, err := c.get(ctx, grpOpenOrders, "/api/v3/market/my-open-orders", map[string]string{"sym": symbolOf(coin)}, true)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Result []struct {
			ID       string          `json:"id"`
			Side     string          `json:"side"`
			Rate     decimal.Decimal `json:"rate"`
			Amount   decimal.Decimal `json:"amount"`
			Fee      decimal.Decimal `json:"fee"`
			ClientID string          `json:"client_id"`
			TS       int64           `json:"ts"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &resp); err != nil || resp.Result == nil {
		return nil, errors.New("open orders: unexpected response")
	}
	out := make([]domain.ExchangeOrder, 0, len(resp.Result))
	for _, r := range resp.Result {
		sd, err := side(r.Side)
		if err != nil || r.ID == "" {
			return nil, errors.New("open orders: unreadable order")
		}
		out = append(out, domain.ExchangeOrder{ID: r.ID, ClientID: r.ClientID, Coin: coin, Side: sd, Rate: r.Rate,
			Amount: r.Amount, Fee: r.Fee, Status: domain.StatusOpen, Time: time.UnixMilli(r.TS)})
	}
	return out, nil
}

// OrderInfo reads one order's state (research B7). Status `unfilled` becomes open, or partially_filled when
// something has filled. An unknown status fails the call (H6: the values may have changed).
func (c *Client) OrderInfo(ctx context.Context, coin string, sd domain.Side, orderID string) (domain.ExchangeOrder, error) {
	data, err := c.get(ctx, grpOrderInfo, "/api/v3/market/order-info",
		map[string]string{"sym": symbolOf(coin), "id": orderID, "sd": string(sd)}, true)
	if err != nil {
		return domain.ExchangeOrder{}, err
	}
	var resp struct {
		Result *struct {
			ID            string          `json:"id"`
			ClientID      string          `json:"client_id"`
			Amount        decimal.Decimal `json:"amount"`
			Rate          decimal.Decimal `json:"rate"`
			Fee           decimal.Decimal `json:"fee"`
			Filled        decimal.Decimal `json:"filled"`
			Status        string          `json:"status"`
			PartialFilled bool            `json:"partial_filled"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &resp); err != nil || resp.Result == nil {
		return domain.ExchangeOrder{}, errors.New("order info: unexpected response")
	}
	r := resp.Result
	o := domain.ExchangeOrder{ID: r.ID, ClientID: r.ClientID, Coin: coin, Side: sd, Rate: r.Rate, Amount: r.Amount, Filled: r.Filled, Fee: r.Fee}
	switch r.Status {
	case "filled":
		o.Status = domain.StatusFilled
	case "cancelled":
		o.Status = domain.StatusCancelled
	case "unfilled":
		o.Status = domain.StatusOpen
		if r.PartialFilled || r.Filled.IsPositive() {
			o.Status = domain.StatusPartiallyFilled
		}
	default:
		return domain.ExchangeOrder{}, fmt.Errorf("order info: unknown status %q", r.Status)
	}
	return o, nil
}

// History lists matched orders since `since`, newest data included, following keyset pages (B8; page pagination is
// deprecated). Rows carry no order status, so Status is empty: callers confirm with OrderInfo.
func (c *Client) History(ctx context.Context, coin string, since time.Time) ([]domain.ExchangeOrder, error) {
	var out []domain.ExchangeOrder
	cursor := ""
	for page := 0; page < maxHistoryPages; page++ {
		q := map[string]string{"sym": symbolOf(coin), "pagination_type": "keyset", "lmt": "100",
			"start": strconv.FormatInt(since.UnixMilli(), 10)}
		if cursor != "" {
			q["cursor"] = cursor
		}
		data, err := c.get(ctx, grpHistory, "/api/v3/market/my-order-history", q, true)
		if err != nil {
			return nil, err
		}
		var resp struct {
			Result []struct {
				OrderID  string          `json:"order_id"`
				ClientID string          `json:"client_id"`
				Side     string          `json:"side"`
				Rate     decimal.Decimal `json:"rate"`
				Fee      decimal.Decimal `json:"fee"`
				Amount   decimal.Decimal `json:"amount"`
				TS       int64           `json:"ts"`
			} `json:"result"`
			Pagination struct {
				Cursor  string `json:"cursor"`
				HasNext bool   `json:"has_next"`
			} `json:"pagination"`
		}
		if err := json.Unmarshal(data, &resp); err != nil || resp.Result == nil {
			return nil, errors.New("order history: unexpected response")
		}
		for _, r := range resp.Result {
			sd, err := side(r.Side)
			if err != nil || r.OrderID == "" {
				return nil, errors.New("order history: unreadable order")
			}
			out = append(out, domain.ExchangeOrder{ID: r.OrderID, ClientID: r.ClientID, Coin: coin, Side: sd, Rate: r.Rate,
				Amount: r.Amount, Fee: r.Fee, Time: time.UnixMilli(r.TS)})
		}
		if !resp.Pagination.HasNext {
			return out, nil
		}
		if resp.Pagination.Cursor == "" || resp.Pagination.Cursor == cursor {
			return nil, errors.New("order history: cursor did not advance")
		}
		cursor = resp.Pagination.Cursor
	}
	return nil, errors.New("order history: too many pages")
}
