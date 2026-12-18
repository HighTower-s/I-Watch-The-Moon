// Package execution turns a buy or sell request into a guarded, recorded limit order (Principles II, VI, VII, XIII).
// It imports only domain, config, risk, sizing, the standard library and decimal.
package execution

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/config"
	"moon/internal/core/risk"
	"moon/internal/core/sizing"
	"moon/internal/domain"
)

// ErrKillSwitchOn is returned by Preview while the kill switch is on.
var ErrKillSwitchOn = errors.New("kill switch is on")

// Request is a buy of AmountTHB worth of Coin ("BTC"), or with Side sell, a sale of AmountCoin coins (All: every
// available coin). An empty Side is a buy.
type Request struct {
	Coin       string
	Side       domain.Side
	AmountTHB  decimal.Decimal
	AmountCoin decimal.Decimal
	All        bool
}

func (r Request) sell() bool { return r.Side == domain.Sell }

func (r Request) side() domain.Side {
	if r.sell() {
		return domain.Sell
	}
	return domain.Buy
}

// Preview is what the user confirms. Nothing is stored. EstFeeTHB is an estimate, and so is EstCoin for a buy; for a
// sell EstCoin is the exact coin amount sent and AmountTHB its value at Price.
type Preview struct {
	Price     decimal.Decimal
	AmountTHB decimal.Decimal
	EstCoin   decimal.Decimal
	EstFeeTHB decimal.Decimal
	FetchedAt time.Time
	Risk      []domain.RiskResult
}

// Result is the outcome of Place. Reason is an English code (a check name, price_moved, a bitkub_N code).
type Result struct {
	AttemptID     string
	Status        domain.Status
	Reason        string
	BitkubOrderID string
}

// Service places orders. Place calls are serialised so two confirms cannot both pass the duplicate check.
type Service struct {
	Ex      domain.Exchange
	Store   domain.Store
	Clock   domain.Clock
	Session domain.Session
	Cfg     config.Config
	NewID   func() string // nil: random UUID v4

	mu sync.Mutex
	wg sync.WaitGroup
}

// Wait blocks until background work that has started (TTL cancels) is done. Timers not yet due are not waited for.
func (s *Service) Wait() { s.wg.Wait() }

func (s *Service) id() string {
	if s.NewID != nil {
		return s.NewID()
	}
	return UUID()
}

// UUID returns a random version 4 UUID (client order IDs, fills, mismatches).
func UUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // no randomness, no safe client ID
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// assessment is one fetch of market data, the sized order and the guard's verdict.
type assessment struct {
	order     sizing.Order
	sized     bool
	sizeErr   error
	notional  decimal.Decimal
	quote     domain.Quote
	results   []domain.RiskResult
	now       time.Time
	hasQuote  bool
	hasTicker bool
}

func (s *Service) assess(ctx context.Context, req Request) assessment {
	a := assessment{now: s.Clock.Now(), notional: req.AmountTHB}
	sym := strings.ToLower(req.Coin) + "_thb"
	in := risk.Input{Coin: req.Coin, Side: req.side(), Now: a.now}
	var errs []error

	if list, err := s.Ex.Symbols(ctx); err != nil {
		errs = append(errs, fmt.Errorf("symbols: %w", err))
	} else {
		for i := range list {
			if list[i].Sym == sym {
				in.Symbol = &list[i]
			}
		}
		if in.Symbol == nil {
			errs = append(errs, fmt.Errorf("symbols: %s not listed", sym))
		}
	}
	quote, asset := s.Ex.BestAsk, "THB"
	if req.sell() {
		quote, asset = s.Ex.BestBid, strings.ToUpper(req.Coin)
	}
	if q, err := quote(ctx, req.Coin); err != nil {
		errs = append(errs, fmt.Errorf("quote: %w", err))
	} else {
		a.quote, a.hasQuote = q, true
		in.Quote = &q
	}
	if !req.sell() { // liquidity is a buy-only check; a sell must not depend on the ticker (Principle II)
		if t, err := s.Ex.Ticker(ctx, req.Coin); err != nil {
			errs = append(errs, fmt.Errorf("ticker: %w", err))
		} else {
			in.Ticker = &t
		}
	}
	if bs, err := s.Ex.Balances(ctx); err != nil {
		errs = append(errs, fmt.Errorf("balances: %w", err))
	} else {
		zero := decimal.Zero
		in.Available = &zero // an asset not listed means none
		for _, b := range bs {
			if b.Currency == asset {
				v := b.Available // available, not total: reserved coins are in open orders (D13)
				in.Available = &v
			}
		}
	}
	in.DataErr = errors.Join(errs...)

	qty := req.AmountCoin
	if req.sell() {
		if req.All && in.Available != nil {
			qty = *in.Available
		}
		in.Quantity = qty
		a.notional = qty.Mul(a.quote.Price) // unsized value, so min_order still judges a sell that cannot be sized
	}
	if in.Symbol != nil && a.hasQuote {
		var o sizing.Order
		var err error
		if req.sell() {
			o, err = sizing.Sell(qty, a.quote.Price, *in.Symbol)
		} else {
			o, err = sizing.Buy(req.AmountTHB, a.quote.Price, *in.Symbol)
		}
		if err != nil {
			a.sizeErr = err
		} else {
			a.order, a.sized, a.notional = o, true, o.Notional
			if req.sell() {
				in.Quantity = o.Quantity
			}
		}
	}
	in.Notional = a.notional
	g := risk.Guard{Session: s.Session, Store: s.Store, Cfg: s.Cfg}
	a.results = g.Check(ctx, in)
	return a
}

// Preview fetches fresh data and shows what a confirm would do. It stores nothing and sends nothing.
func (s *Service) Preview(ctx context.Context, req Request) (Preview, error) {
	if s.Session.KillSwitch() {
		return Preview{}, ErrKillSwitchOn
	}
	a := s.assess(ctx, req)
	p := Preview{AmountTHB: a.notional, Risk: a.results, FetchedAt: a.quote.FetchedAt}
	if a.sized {
		p.Price, p.EstCoin, p.EstFeeTHB = a.order.Price, a.order.Quantity, a.order.Notional.Mul(s.Cfg.FeeRate)
	} else if a.sizeErr != nil && risk.Passed(a.results) {
		return Preview{}, a.sizeErr // the guard did not catch it; do not offer an order that cannot be sized
	}
	return p, nil
}

// Place re-fetches the ask (bid for a sell) and runs the guard again; if the sized price is worse than previewPrice
// (above it for a buy, below it for a sell) it rejects with price_moved. A passing live order is saved as `submitting` before it is sent (Principle VII). Errors mean the
// order was NOT sent, except where the Result says otherwise.
func (s *Service) Place(ctx context.Context, req Request, previewPrice decimal.Decimal) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	a := s.assess(ctx, req)
	at := domain.Attempt{ID: s.id(), CreatedAt: a.now, UpdatedAt: a.now, Coin: req.Coin, Side: req.side(),
		AmountTHB: a.notional, Price: a.order.Price, DryRun: s.Session.DryRun(), Status: domain.StatusSubmitting}

	reason := ""
	switch f, failed := risk.FirstFailure(a.results); {
	case failed:
		reason = risk.ReasonCode(f)
	case a.sizeErr != nil:
		reason = string(domain.CheckMinOrder)
	case !req.sell() && a.order.Price.GreaterThan(previewPrice), req.sell() && a.order.Price.LessThan(previewPrice):
		reason = "price_moved"
	}
	if req.sell() {
		at.AmountCoin = a.order.Quantity
	}
	switch {
	case reason != "":
		at.Status, at.RejectReason = domain.StatusRejected, reason
	case at.DryRun:
		at.Status = domain.StatusSimulated
	}

	if err := s.Store.SaveAttempt(ctx, at); err != nil {
		return Result{}, fmt.Errorf("save attempt: %w", err) // nothing sent
	}
	if err := risk.Record(ctx, s.Store, at.ID, a.results); err != nil {
		if at.Status == domain.StatusSubmitting {
			_ = s.Store.UpdateAttempt(ctx, at.ID, domain.StatusRejected, "", "record_failed")
		}
		return Result{AttemptID: at.ID}, fmt.Errorf("record guard results: %w", err) // nothing sent
	}
	if at.Status != domain.StatusSubmitting {
		return Result{AttemptID: at.ID, Status: at.Status, Reason: reason}, nil
	}
	return s.send(ctx, at, a)
}

// send places the saved `submitting` attempt and records what came back.
func (s *Service) send(ctx context.Context, at domain.Attempt, a assessment) (Result, error) {
	res := Result{AttemptID: at.ID}
	amt := at.AmountTHB
	if at.Side == domain.Sell {
		amt = at.AmountCoin
	}
	placed, err := s.Ex.PlaceLimit(ctx, domain.PlaceRequest{Coin: at.Coin, Side: at.Side, Amount: amt, Rate: at.Price, ClientID: at.ID})
	var xe *domain.ExchangeError
	switch {
	case err == nil:
		res.Status, res.BitkubOrderID = domain.StatusOpen, placed.OrderID
		if uerr := s.Store.UpdateAttempt(ctx, at.ID, domain.StatusOpen, placed.OrderID, ""); uerr != nil {
			return res, fmt.Errorf("order %s placed but its status was not saved: %w", placed.OrderID, uerr)
		}
		s.startTTL(at.ID, at.Coin, at.Side, placed.OrderID)
	case errors.Is(err, domain.ErrUncertain):
		return s.recoverAttempt(ctx, at), nil
	case errors.As(err, &xe):
		return s.fail(ctx, res, xe.Code)
	default:
		return s.fail(ctx, res, string(domain.CheckDataError)) // the adapter returns ErrUncertain whenever the order might exist
	}
	return res, nil
}

func (s *Service) fail(ctx context.Context, res Result, reason string) (Result, error) {
	res.Status, res.Reason = domain.StatusFailed, reason
	if err := s.Store.UpdateAttempt(ctx, res.AttemptID, domain.StatusFailed, "", reason); err != nil {
		return res, fmt.Errorf("record failure: %w", err)
	}
	return res, nil
}
