// Package sizing turns a THB amount into a coin quantity at the best price (Principle VIII). Decimals only.
package sizing

import (
	"errors"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

var (
	// ErrBelowMin: after rounding, the order is worth less than Symbol.MinQuoteSize (or nothing at all).
	ErrBelowMin = errors.New("order is below the minimum order size")
	// ErrBadInput: non-positive amount or price, a missing step, or an untradable symbol. Fails closed (Principle II).
	ErrBadInput = errors.New("invalid sizing input")
)

// Order is a sized limit order. Notional is Quantity * Price in THB.
type Order struct {
	Price, Quantity, Notional decimal.Decimal
}

// Buy sizes a buy of amountTHB at the best ask. The price rounds up to price_step (so the limit still reaches
// the ask) and the quantity rounds down to quantity_step, so the order never costs more than amountTHB.
func Buy(amountTHB, ask decimal.Decimal, s domain.Symbol) (Order, error) {
	if err := check(amountTHB, ask, s); err != nil {
		return Order{}, err
	}
	price := ask.Div(s.PriceStep).Ceil().Mul(s.PriceStep)
	qty := floorTo(amountTHB.DivRound(price, 32), s.QuantityStep)
	return finish(price, qty, s)
}

// Sell sizes a sell of qty coins at the best bid. The price rounds down to price_step (so the limit still reaches
// the bid) and the quantity rounds down to quantity_step, so it never sells more than the user holds.
func Sell(qty, bid decimal.Decimal, s domain.Symbol) (Order, error) {
	if err := check(qty, bid, s); err != nil {
		return Order{}, err
	}
	return finish(floorTo(bid, s.PriceStep), floorTo(qty, s.QuantityStep), s)
}

func check(amount, price decimal.Decimal, s domain.Symbol) error {
	if !amount.IsPositive() || !price.IsPositive() || !s.QuantityStep.IsPositive() || !s.PriceStep.IsPositive() || !s.Tradable {
		return ErrBadInput
	}
	return nil
}

func floorTo(v, step decimal.Decimal) decimal.Decimal { return v.Div(step).Floor().Mul(step) }

func finish(price, qty decimal.Decimal, s domain.Symbol) (Order, error) {
	n := qty.Mul(price)
	if !qty.IsPositive() || !price.IsPositive() || n.LessThan(s.MinQuoteSize) {
		return Order{}, ErrBelowMin
	}
	return Order{Price: price, Quantity: qty, Notional: n}, nil
}
