// Package risk is the one guard every order passes (Principles II and VI). It imports only domain, config,
// the standard library and decimal.
package risk

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/config"
	"moon/internal/domain"
)

// Input is one order to judge, with the market data the caller gathered. A nil pointer means the data is
// missing, which blocks (Principle II). DataErr carries any error from fetching it.
type Input struct {
	Coin string
	Side domain.Side
	// Notional is the order's value in THB: the THB amount of a buy, quantity x price of a sell.
	Notional decimal.Decimal
	// Quantity is the coin amount of a sell.
	Quantity decimal.Decimal
	Now      time.Time
	Symbol   *domain.Symbol
	Quote    *domain.Quote
	Ticker   *domain.Ticker
	// Available is the available THB (buys) or coin (sells).
	Available *decimal.Decimal
	DataErr   error
}

// Guard judges orders against the session, the store and the config.
type Guard struct {
	Session domain.Session
	Store   domain.Store
	Cfg     config.Config
}

// futureSkew is how far ahead of now a data timestamp may be before the data counts as inconsistent.
const futureSkew = 2 * time.Second

// Check evaluates every check that applies and returns all results in a fixed order; the first failure decides
// (FirstFailure). Sells skip the buy-only checks (budget, per-order max, max orders, liquidity, reconciled and
// data_error) so exits keep working when data or Bitkub is unavailable (Principle II).
func (g Guard) Check(ctx context.Context, in Input) []domain.RiskResult {
	buy := in.Side == domain.Buy
	var rs []domain.RiskResult
	add := func(c domain.Check, ok bool, format string, args ...any) {
		rs = append(rs, domain.RiskResult{Check: c, Passed: ok, Detail: fmt.Sprintf(format, args...), CreatedAt: in.Now})
	}
	fee := in.Notional.Mul(g.Cfg.FeeRate)
	dup, dupErr := g.Store.InFlight(ctx, in.Coin, in.Side)

	add(domain.CheckKillSwitch, !g.Session.KillSwitch(), "kill switch %s", onOff(g.Session.KillSwitch()))

	if buy {
		// Lookups that can fail: an error blocks buys as data_error (Principle II).
		var dataErrs []string
		if in.DataErr != nil {
			dataErrs = append(dataErrs, "market data: "+in.DataErr.Error())
		}
		unknown, err := g.unknownLive(ctx)
		if err != nil {
			dataErrs = append(dataErrs, "store: "+err.Error())
		}
		if dupErr != nil {
			dataErrs = append(dataErrs, "store: "+dupErr.Error())
		}
		switch ra := g.Session.ReconciledAt(); {
		case unknown != "":
			add(domain.CheckReconciled, false, "attempt %s is unknown; resolve it first", unknown)
		case ra.IsZero():
			add(domain.CheckReconciled, false, "not reconciled with Bitkub since connect")
		case in.Now.Sub(ra) > g.Cfg.ReconcileMaxAge:
			add(domain.CheckReconciled, false, "last reconciliation %s ago, limit %s", in.Now.Sub(ra), g.Cfg.ReconcileMaxAge)
		default:
			add(domain.CheckReconciled, true, "reconciled %s ago", in.Now.Sub(ra))
		}
		if len(dataErrs) > 0 {
			add(domain.CheckDataError, false, "%s", strings.Join(dataErrs, "; "))
		} else {
			add(domain.CheckDataError, true, "no data errors")
		}

		total := g.Session.Spent().Add(in.Notional).Add(fee)
		add(domain.CheckBudget, !total.GreaterThan(g.Session.Budget()), "spent+order+fee %s, budget %s", total, g.Session.Budget())
		add(domain.CheckPerOrderMax, !in.Notional.GreaterThan(g.Session.PerOrderMax()), "order %s, per-order max %s", in.Notional, g.Session.PerOrderMax())
		add(domain.CheckMaxOrders, g.Session.OrdersPlaced() < g.Session.MaxOrders(), "orders placed %d, max %d", g.Session.OrdersPlaced(), g.Session.MaxOrders())
	}

	if in.Symbol == nil {
		add(domain.CheckMinOrder, false, "symbol data missing")
	} else {
		add(domain.CheckMinOrder, !in.Notional.LessThan(in.Symbol.MinQuoteSize), "order %s, minimum %s", in.Notional, in.Symbol.MinQuoteSize)
	}

	need, asset := in.Quantity, in.Coin
	if buy {
		need, asset = in.Notional.Add(fee), "THB"
	}
	switch {
	case in.Available == nil:
		add(domain.CheckBalance, false, "available %s unknown", asset)
	default:
		add(domain.CheckBalance, !in.Available.LessThan(need), "available %s %s, need %s", asset, *in.Available, need)
	}

	switch {
	case dupErr != nil && buy:
		add(domain.CheckDuplicateInflight, false, "in-flight lookup failed: %s", dupErr)
	case dupErr != nil:
		add(domain.CheckDuplicateInflight, true, "in-flight lookup failed; a sell may still run (Principle II): %s", dupErr)
	default:
		add(domain.CheckDuplicateInflight, !dup, "in-flight %s %s order: %t", in.Coin, in.Side, dup)
	}

	fresh, why := g.fresh(in, buy)
	add(domain.CheckFreshData, fresh, "%s", why)

	if in.Symbol == nil {
		add(domain.CheckTradable, false, "symbol data missing")
	} else {
		add(domain.CheckTradable, in.Symbol.Tradable, "%s tradable: %t", in.Symbol.Sym, in.Symbol.Tradable)
	}

	if buy {
		ok, detail := g.liquid(in.Ticker)
		add(domain.CheckLiquidity, ok, "%s", detail)
	}
	return rs
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// unknownLive returns the ID of a live attempt in status unknown on any coin, if there is one.
func (g Guard) unknownLive(ctx context.Context) (string, error) {
	as, err := g.Store.NonTerminal(ctx)
	if err != nil {
		return "", err
	}
	for _, a := range as {
		if a.Status == domain.StatusUnknown && !a.DryRun {
			return a.ID, nil
		}
	}
	return "", nil
}

// fresh checks the quote (and, for buys, the ticker) against freshness_limit.
func (g Guard) fresh(in Input, buy bool) (bool, string) {
	type stamp struct {
		name string
		at   time.Time
		ok   bool
	}
	stamps := []stamp{{"quote", time.Time{}, false}}
	if in.Quote != nil {
		stamps[0] = stamp{"quote", in.Quote.FetchedAt, true}
	}
	if buy {
		s := stamp{name: "ticker"}
		if in.Ticker != nil {
			s.at, s.ok = in.Ticker.FetchedAt, true
		}
		stamps = append(stamps, s)
	}
	for _, s := range stamps {
		age := in.Now.Sub(s.at)
		switch {
		case !s.ok || s.at.IsZero():
			return false, s.name + " data missing"
		case age > g.Cfg.FreshnessLimit:
			return false, fmt.Sprintf("%s is %s old, limit %s", s.name, age, g.Cfg.FreshnessLimit)
		case age < -futureSkew:
			return false, fmt.Sprintf("%s timestamp is %s in the future", s.name, -age)
		}
	}
	return true, "market data is fresh"
}

// liquid checks spread (ask-bid)/ask in percent and 24h quote volume (FR-007, research D16). The detail starts
// with "spread:" or "volume:" naming the failing part, or "data:" when the ticker is missing.
func (g Guard) liquid(tk *domain.Ticker) (bool, string) {
	if tk == nil {
		return false, "data: ticker missing"
	}
	if !tk.LowestAsk.IsPositive() || !tk.HighestBid.IsPositive() || tk.HighestBid.GreaterThan(tk.LowestAsk) {
		return false, fmt.Sprintf("spread: invalid book, bid %s ask %s", tk.HighestBid, tk.LowestAsk)
	}
	spread := tk.LowestAsk.Sub(tk.HighestBid).Div(tk.LowestAsk).Mul(decimal.NewFromInt(100))
	if spread.GreaterThan(g.Cfg.MaxSpreadPct) {
		return false, fmt.Sprintf("spread: %s%% above limit %s%%", spread.StringFixed(4), g.Cfg.MaxSpreadPct)
	}
	if tk.QuoteVolume.LessThan(g.Cfg.MinQuoteVolumeTHB) {
		return false, fmt.Sprintf("volume: 24h %s THB below limit %s", tk.QuoteVolume, g.Cfg.MinQuoteVolumeTHB)
	}
	return true, fmt.Sprintf("spread %s%%, 24h volume %s THB", spread.StringFixed(4), tk.QuoteVolume)
}

// Passed reports whether every result passed.
func Passed(rs []domain.RiskResult) bool {
	_, failed := FirstFailure(rs)
	return !failed
}

// FirstFailure returns the failure that decides the outcome.
func FirstFailure(rs []domain.RiskResult) (domain.RiskResult, bool) {
	for _, r := range rs {
		if !r.Passed {
			return r, true
		}
	}
	return domain.RiskResult{}, false
}

// ReasonCode is the English code stored as reject_reason and mapped to Thai: the check name, except liquidity,
// which names its failing part (liquidity_spread, liquidity_volume).
func ReasonCode(r domain.RiskResult) string {
	if r.Check == domain.CheckLiquidity {
		switch {
		case strings.HasPrefix(r.Detail, "spread:"):
			return "liquidity_spread"
		case strings.HasPrefix(r.Detail, "volume:"):
			return "liquidity_volume"
		}
	}
	return string(r.Check)
}
