package bitkub

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

// symbolsTTL is how long the symbol list is reused (research D8).
const symbolsTTL = 5 * time.Minute

// Symbols returns the THB spot pairs with their trading rules, cached for 5 minutes. Pairs quoted in anything
// but THB are dropped (FR-019). Malformed rows are skipped, so that coin simply reads as missing and blocks; if the
// list cannot be fetched after the cache expires the call fails rather than serve stale rules (Principle II).
// Tradable means active and neither buying nor selling is frozen.
func (c *Client) Symbols(ctx context.Context) ([]domain.Symbol, error) {
	c.symMu.Lock()
	defer c.symMu.Unlock()
	if c.symCache != nil && c.now().Sub(c.symAt) < symbolsTTL {
		return append([]domain.Symbol(nil), c.symCache...), nil
	}
	data, err := c.get(ctx, grpBook, "/api/v3/market/symbols", nil, false)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Result []json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(data, &resp); err != nil || resp.Result == nil {
		return nil, errors.New("symbols: unexpected response")
	}
	now := c.now()
	out := make([]domain.Symbol, 0, len(resp.Result))
	for _, raw := range resp.Result {
		var r struct {
			Symbol       string          `json:"symbol"`
			QuoteAsset   string          `json:"quote_asset"`
			Status       string          `json:"status"`
			FreezeBuy    bool            `json:"freeze_buy"`
			FreezeSell   bool            `json:"freeze_sell"`
			MinQuoteSize decimal.Decimal `json:"min_quote_size"`
			PriceStep    decimal.Decimal `json:"price_step"`
			QuantityStep decimal.Decimal `json:"quantity_step"`
			BaseScale    *int            `json:"base_asset_scale"`
			QuoteScale   *int            `json:"quote_asset_scale"`
		}
		if json.Unmarshal(raw, &r) != nil || r.QuoteAsset != "THB" || !strings.HasSuffix(strings.ToUpper(r.Symbol), "_THB") ||
			r.MinQuoteSize.IsNegative() || !r.PriceStep.IsPositive() || !r.QuantityStep.IsPositive() ||
			r.BaseScale == nil || r.QuoteScale == nil || *r.BaseScale < 0 || *r.QuoteScale < 0 {
			continue
		}
		out = append(out, domain.Symbol{
			Sym: strings.ToLower(r.Symbol), MinQuoteSize: r.MinQuoteSize, QuantityStep: r.QuantityStep, PriceStep: r.PriceStep,
			BaseScale: *r.BaseScale, QuoteScale: *r.QuoteScale,
			Tradable: r.Status == "active" && !r.FreezeBuy && !r.FreezeSell, FetchedAt: now,
		})
	}
	c.symCache, c.symAt = out, now
	return append([]domain.Symbol(nil), out...), nil
}
