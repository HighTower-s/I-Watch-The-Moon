// Package testutil has the fakes core tests use instead of Bitkub, SQLite and the wall clock.
package testutil

import (
	"context"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
)

// FakeClock is a manual clock: time moves only through Advance.
type FakeClock struct {
	mu      sync.Mutex
	now     time.Time
	waiters []waiter
}

type waiter struct {
	at time.Time
	ch chan time.Time
	fn func()
}

// NewFakeClock returns a fake clock that starts at start.
func NewFakeClock(start time.Time) *FakeClock { return &FakeClock{now: start} }

// Now implements domain.Clock.
func (c *FakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// After implements domain.Clock.
func (c *FakeClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	if d <= 0 {
		ch <- c.now
		return ch
	}
	c.waiters = append(c.waiters, waiter{at: c.now.Add(d), ch: ch})
	return ch
}

// AfterFunc schedules f; Advance runs it inline, so a test sees its effect as soon as Advance returns.
func (c *FakeClock) AfterFunc(d time.Duration, f func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.waiters = append(c.waiters, waiter{at: c.now.Add(d), fn: f})
}

// Advance moves time forward and fires every timer that is due.
func (c *FakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	var due []func()
	keep := c.waiters[:0]
	for _, w := range c.waiters {
		switch {
		case w.at.After(c.now):
			keep = append(keep, w)
		case w.fn != nil:
			due = append(due, w.fn)
		default:
			w.ch <- c.now
		}
	}
	c.waiters = keep
	c.mu.Unlock()
	for _, f := range due { // outside the lock: f may call Now
		f()
	}
}

// FakeStore keeps everything in memory. Set Err[method] to make that method fail, e.g. Err["InFlight"].
type FakeStore struct {
	mu          sync.Mutex
	Err         map[string]error
	AttemptList []domain.Attempt
	Risk        map[string][]domain.RiskResult
	FillList    []domain.Fill
	Mismatches  []domain.Mismatch
}

// NewFakeStore returns an empty fake store.
func NewFakeStore() *FakeStore {
	return &FakeStore{Err: map[string]error{}, Risk: map[string][]domain.RiskResult{}}
}

func (s *FakeStore) fail(m string) error { return s.Err[m] }

// SaveAttempt implements domain.Store.
func (s *FakeStore) SaveAttempt(_ context.Context, a domain.Attempt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fail("SaveAttempt"); err != nil {
		return err
	}
	s.AttemptList = append(s.AttemptList, a)
	return nil
}

// UpdateAttempt implements domain.Store.
func (s *FakeStore) UpdateAttempt(_ context.Context, id string, st domain.Status, bitkubID, rejectReason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fail("UpdateAttempt"); err != nil {
		return err
	}
	for i := range s.AttemptList {
		if s.AttemptList[i].ID == id {
			s.AttemptList[i].Status = st
			if bitkubID != "" {
				s.AttemptList[i].BitkubOrderID = bitkubID
			}
			if rejectReason != "" {
				s.AttemptList[i].RejectReason = rejectReason
			}
			return nil
		}
	}
	return domain.ErrNotFound
}

// SaveRiskResults implements domain.Store.
func (s *FakeStore) SaveRiskResults(_ context.Context, id string, rs []domain.RiskResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fail("SaveRiskResults"); err != nil {
		return err
	}
	s.Risk[id] = append(s.Risk[id], rs...)
	return nil
}

// SaveFill implements domain.Store.
func (s *FakeStore) SaveFill(_ context.Context, f domain.Fill) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fail("SaveFill"); err != nil {
		return err
	}
	s.FillList = append(s.FillList, f)
	return nil
}

// RiskResults returns the results saved for one attempt.
func (s *FakeStore) RiskResults(_ context.Context, id string) ([]domain.RiskResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fail("RiskResults"); err != nil {
		return nil, err
	}
	return append([]domain.RiskResult(nil), s.Risk[id]...), nil
}

// ListMismatches returns the saved mismatches, newest (last saved) first.
func (s *FakeStore) ListMismatches(_ context.Context, limit int) ([]domain.Mismatch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fail("ListMismatches"); err != nil {
		return nil, err
	}
	var out []domain.Mismatch
	for i := len(s.Mismatches) - 1; i >= 0 && (limit <= 0 || len(out) < limit); i-- {
		out = append(out, s.Mismatches[i])
	}
	return out, nil
}

// SaveMismatch implements domain.Store.
func (s *FakeStore) SaveMismatch(_ context.Context, m domain.Mismatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fail("SaveMismatch"); err != nil {
		return err
	}
	s.Mismatches = append(s.Mismatches, m)
	return nil
}

// Attempts returns newest first, like the real store.
func (s *FakeStore) Attempts(_ context.Context, limit int, before time.Time) ([]domain.Attempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fail("Attempts"); err != nil {
		return nil, err
	}
	var out []domain.Attempt
	for i := len(s.AttemptList) - 1; i >= 0 && (limit <= 0 || len(out) < limit); i-- {
		if a := s.AttemptList[i]; before.IsZero() || a.CreatedAt.Before(before) {
			out = append(out, a)
		}
	}
	return out, nil
}

// InFlight implements domain.Store.
func (s *FakeStore) InFlight(_ context.Context, coin string, side domain.Side) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fail("InFlight"); err != nil {
		return false, err
	}
	for _, a := range s.AttemptList {
		if a.Coin != coin || a.Side != side || a.DryRun {
			continue
		}
		for _, st := range domain.NonTerminal {
			if a.Status == st {
				return true, nil
			}
		}
	}
	return false, nil
}

// Fills returns the fills recorded for one attempt, in the order they were saved.
func (s *FakeStore) Fills(_ context.Context, attemptID string) ([]domain.Fill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fail("Fills"); err != nil {
		return nil, err
	}
	var out []domain.Fill
	for _, f := range s.FillList {
		if f.AttemptID == attemptID {
			out = append(out, f)
		}
	}
	return out, nil
}

// NonTerminal returns attempts that can still change, oldest first (insertion order).
func (s *FakeStore) NonTerminal(_ context.Context) ([]domain.Attempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fail("NonTerminal"); err != nil {
		return nil, err
	}
	var out []domain.Attempt
	for _, a := range s.AttemptList {
		for _, st := range domain.NonTerminal {
			if a.Status == st {
				out = append(out, a)
			}
		}
	}
	return out, nil
}

// FakeExchange returns the values you set and records calls. Err[method] makes a method fail.
type FakeExchange struct {
	mu          sync.Mutex
	Err         map[string]error
	SymbolList  []domain.Symbol
	Ask, Bid    domain.Quote
	TickerValue domain.Ticker
	BalanceList []domain.Balance
	PlaceResult domain.Placed
	Open        []domain.ExchangeOrder
	OpenByCoin  map[string][]domain.ExchangeOrder // when set, OpenOrders answers per coin instead of Open
	OpenCoins   []string                          // coins OpenOrders was asked for, in order
	Info        domain.ExchangeOrder
	HistoryList []domain.ExchangeOrder
	Calls       []string
	Placed      []domain.PlaceRequest
}

// NewFakeExchange returns a fake exchange with no data set.
func NewFakeExchange() *FakeExchange { return &FakeExchange{Err: map[string]error{}} }

func (e *FakeExchange) call(m string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.Calls = append(e.Calls, m)
	return e.Err[m]
}

// Symbols implements domain.Exchange.
func (e *FakeExchange) Symbols(context.Context) ([]domain.Symbol, error) {
	return e.SymbolList, e.call("Symbols")
}

// BestAsk implements domain.Exchange.
func (e *FakeExchange) BestAsk(context.Context, string) (domain.Quote, error) {
	return e.Ask, e.call("BestAsk")
}

// BestBid implements domain.Exchange.
func (e *FakeExchange) BestBid(context.Context, string) (domain.Quote, error) {
	return e.Bid, e.call("BestBid")
}

// Ticker implements domain.Exchange.
func (e *FakeExchange) Ticker(context.Context, string) (domain.Ticker, error) {
	return e.TickerValue, e.call("Ticker")
}

// Balances implements domain.Exchange.
func (e *FakeExchange) Balances(context.Context) ([]domain.Balance, error) {
	return e.BalanceList, e.call("Balances")
}

// PlaceLimit implements domain.Exchange.
func (e *FakeExchange) PlaceLimit(_ context.Context, r domain.PlaceRequest) (domain.Placed, error) {
	err := e.call("PlaceLimit")
	e.mu.Lock()
	e.Placed = append(e.Placed, r)
	e.mu.Unlock()
	return e.PlaceResult, err
}

// Cancel implements domain.Exchange.
func (e *FakeExchange) Cancel(context.Context, string, domain.Side, string) error {
	return e.call("Cancel")
}

// OpenOrders implements domain.Exchange.
func (e *FakeExchange) OpenOrders(_ context.Context, coin string) ([]domain.ExchangeOrder, error) {
	err := e.call("OpenOrders")
	e.mu.Lock()
	defer e.mu.Unlock()
	e.OpenCoins = append(e.OpenCoins, coin)
	if e.OpenByCoin != nil {
		return e.OpenByCoin[coin], err
	}
	return e.Open, err
}

// OrderInfo implements domain.Exchange.
func (e *FakeExchange) OrderInfo(context.Context, string, domain.Side, string) (domain.ExchangeOrder, error) {
	return e.Info, e.call("OrderInfo")
}

// History implements domain.Exchange.
func (e *FakeExchange) History(context.Context, string, time.Time) ([]domain.ExchangeOrder, error) {
	return e.HistoryList, e.call("History")
}

var (
	_ domain.Store    = (*FakeStore)(nil)
	_ domain.Exchange = (*FakeExchange)(nil)
	_ domain.Clock    = (*FakeClock)(nil)
)

// FakeSession is a plain-values domain.Session for core tests.
type FakeSession struct {
	BudgetV, PerOrderMaxV, SpentV decimal.Decimal
	MaxOrdersV, OrdersPlacedV     int
	Kill, Dry                     bool
	Reconciled                    time.Time
}

// Budget implements domain.Session.
func (s *FakeSession) Budget() decimal.Decimal { return s.BudgetV }

// PerOrderMax implements domain.Session.
func (s *FakeSession) PerOrderMax() decimal.Decimal { return s.PerOrderMaxV }

// MaxOrders implements domain.Session.
func (s *FakeSession) MaxOrders() int { return s.MaxOrdersV }

// Spent implements domain.Session.
func (s *FakeSession) Spent() decimal.Decimal { return s.SpentV }

// OrdersPlaced implements domain.Session.
func (s *FakeSession) OrdersPlaced() int { return s.OrdersPlacedV }

// KillSwitch implements domain.Session.
func (s *FakeSession) KillSwitch() bool { return s.Kill }

// DryRun implements domain.Session.
func (s *FakeSession) DryRun() bool { return s.Dry }

// ReconciledAt implements domain.Session.
func (s *FakeSession) ReconciledAt() time.Time { return s.Reconciled }

var _ domain.Session = (*FakeSession)(nil)
