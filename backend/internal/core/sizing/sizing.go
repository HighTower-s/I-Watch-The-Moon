// Package sizing turns a THB amount (buy) or a coin quantity (sell) into a Bitkub limit order (Principle VIII).
// Decimals only.
//
// Rounding rules rest on hypothesis H10 (research.md): `quantity_step` in the symbols response is NOT used, because
// its meaning is undocumented and it reads 1 for BTC_THB. Instead the coin quantity uses `base_asset_scale` decimals
// and the THB amount uses `quote_asset_scale` decimals, the price uses `price_step` (price_step == 10^-price_scale
// for all 466 THB pairs). If Bitkub wants coarser amounts it refuses the order (error 15 or similar), which is safe.
package sizing

import (
	"errors"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

var (
	// ErrBelowMin: after rounding, the order is worth less than Symbol.MinQuoteSize (or buys no coin at all).
	ErrBelowMin = errors.New("order is below the minimum order size")
	// ErrBadInput: non-positive amount or price, a missing price step, a negative scale, or an untradable symbol.
	// Fails closed (Principle II).
	ErrBadInput = errors.New("invalid sizing input")
)

// Order is a sized limit order. For a buy, Notional is the THB amount Bitkub is told to spend (`amt`) and Quantity
// is only an estimate of the coin received. For a sell, Quantity is the coin amount sent (`amt`) and Notional is
// Quantity x Price.
type Order struct {
	Price, Quantity, Notional decimal.Decimal
}

// Buy sizes a buy of amountTHB at the best ask. The price rounds up to price_step so the limit still reaches the ask,
// and the THB amount rounds down to quote_asset_scale decimals so the order never costs more than asked.
func Buy(amountTHB, ask decimal.Decimal, s domain.Symbol) (Order, error) {
	if err := check(amountTHB, ask, s); err != nil {
		return Order{}, err
	}
	price := ask.Div(s.PriceStep).Ceil().Mul(s.PriceStep)
	amt := amountTHB.RoundDown(int32(s.QuoteScale))
	qty := amt.DivRound(price, 32).RoundDown(int32(s.BaseScale))
	if !qty.IsPositive() || amt.LessThan(s.MinQuoteSize) {
		return Order{}, ErrBelowMin
	}
	return Order{Price: price, Quantity: qty, Notional: amt}, nil
}

// Sell sizes a sell of qty coins at the best bid. The price rounds down to price_step so the limit still reaches the
// bid, and the quantity rounds down to base_asset_scale decimals so it never sells more than the user holds.
func Sell(qty, bid decimal.Decimal, s domain.Symbol) (Order, error) {
	if err := check(qty, bid, s); err != nil {
		return Order{}, err
	}
	price := bid.Div(s.PriceStep).Floor().Mul(s.PriceStep)
	q := qty.RoundDown(int32(s.BaseScale))
	n := q.Mul(price)
	if !q.IsPositive() || !price.IsPositive() || n.LessThan(s.MinQuoteSize) {
		return Order{}, ErrBelowMin
	}
	return Order{Price: price, Quantity: q, Notional: n}, nil
}

func check(amount, price decimal.Decimal, s domain.Symbol) error {
	if !amount.IsPositive() || !price.IsPositive() || !s.PriceStep.IsPositive() || s.BaseScale < 0 || s.QuoteScale < 0 || !s.Tradable {
		return ErrBadInput
	}
	return nil
}
