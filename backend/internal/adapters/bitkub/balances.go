package bitkub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

// Balances returns the wallet balances from the v4 endpoint (research B9, D13). Amounts are strings in the
// response and become exact decimals; anything unreadable fails the call (Principle II).
func (c *Client) Balances(ctx context.Context) ([]domain.Balance, error) {
	data, err := c.get(ctx, grpBalances, "/api/v4/wallet/balances", nil, true)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Data []struct {
			Currency  string `json:"currency"`
			Available string `json:"available"`
			Reserved  string `json:"reserved"`
			Total     string `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &resp); err != nil || resp.Data == nil {
		return nil, errors.New("balances: unexpected response")
	}
	now := c.now()
	out := make([]domain.Balance, 0, len(resp.Data))
	for _, r := range resp.Data {
		b := domain.Balance{Currency: r.Currency, FetchedAt: now}
		for _, f := range []struct {
			in  string
			out *decimal.Decimal
		}{{r.Available, &b.Available}, {r.Reserved, &b.Reserved}, {r.Total, &b.Total}} {
			v, err := decimal.NewFromString(f.in)
			if err != nil || v.IsNegative() {
				return nil, fmt.Errorf("balances: bad amount for %q", r.Currency)
			}
			*f.out = v
		}
		if b.Currency == "" {
			return nil, errors.New("balances: empty currency")
		}
		out = append(out, b)
	}
	return out, nil
}
