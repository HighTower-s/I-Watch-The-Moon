package bitkub

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

// Ticker returns the best bid, best ask and 24h THB volume for liquidity checks (research D16). The public
// ticker answers with a bare JSON array (recorded fixture, H8); the error/result envelope is accepted too.
func (c *Client) Ticker(ctx context.Context, coin string) (domain.Ticker, error) {
	sym := symbolOf(coin)
	data, err := c.get(ctx, grpBook, "/api/v3/market/ticker", map[string]string{"sym": sym}, false)
	if err != nil {
		return domain.Ticker{}, err
	}
	var rows []struct {
		Symbol      string           `json:"symbol"`
		HighestBid  decimal.Decimal  `json:"highest_bid"`
		LowestAsk   decimal.Decimal  `json:"lowest_ask"`
		QuoteVolume *decimal.Decimal `json:"quote_volume"`
	}
	var env struct {
		Result json.RawMessage `json:"result"`
	}
	raw := data
	if json.Unmarshal(data, &env) == nil && env.Result != nil {
		raw = env.Result
	}
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) == 0 {
		return domain.Ticker{}, errors.New("ticker: unexpected response")
	}
	r := rows[0]
	if !strings.EqualFold(r.Symbol, sym) || r.QuoteVolume == nil {
		return domain.Ticker{}, errors.New("ticker: wrong symbol or missing fields")
	}
	return domain.Ticker{Sym: sym, HighestBid: r.HighestBid, LowestAsk: r.LowestAsk, QuoteVolume: *r.QuoteVolume, FetchedAt: c.now()}, nil
}
