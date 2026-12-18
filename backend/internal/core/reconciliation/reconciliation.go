// Package reconciliation makes local attempts agree with Bitkub (FR-014, Principle III): Bitkub wins and every
// disagreement is recorded as a Mismatch. It imports only core packages, domain, the standard library and decimal.
package reconciliation

import (
	"context"
	"fmt"
	"sync"
	"time"

	"moon/internal/core/execution"
	"moon/internal/core/positions"
	"moon/internal/domain"
)

// submitGrace leaves a `submitting` attempt alone while Place may still be sending it (its send times out at 90 s),
// so a run cannot race the order it is placing.
const submitGrace = 2 * time.Minute

// abandonedWindow is how far back abandoned attempts are re-checked. shortcut: older abandoned orders are not
// looked for again; widen it if Bitkub ever surfaces orders that late.
const abandonedWindow = 24 * time.Hour

// historyRows bounds the attempts read to learn which Bitkub orders are ours.
const historyRows = 500

// Reconciler runs one reconciliation at a time.
type Reconciler struct {
	Ex        domain.Exchange
	Store     domain.Store
	Clock     domain.Clock
	Exec      *execution.Service // ApplyInfo records fills and status the same way the order path does
	Positions positions.Service  // the coin set (D18)

	mu       sync.Mutex
	reported map[string]bool // unknown_on_bitkub orders already recorded, so an open order is reported once
}

// Run reconciles once. Any error stops the run and is returned; the caller (httpapi's runner) then resets
// Session.reconciled_at to zero so buys are blocked until the next successful run.
func (r *Reconciler) Run(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.Clock.Now()

	live, err := r.Store.NonTerminal(ctx)
	if err != nil {
		return fmt.Errorf("attempts: %w", err)
	}
	recent, err := r.Store.Attempts(ctx, historyRows, time.Time{})
	if err != nil {
		return fmt.Errorf("attempts: %w", err)
	}
	ours := map[string]bool{}
	for _, a := range append(append([]domain.Attempt(nil), live...), recent...) {
		ours[a.ID] = true
		if a.BitkubOrderID != "" {
			ours[a.BitkubOrderID] = true
		}
	}

	for _, a := range live {
		if a.DryRun {
			continue
		}
		if err := r.attempt(ctx, a, now); err != nil {
			return err
		}
	}
	for _, a := range recent {
		if a.DryRun || a.Status != domain.StatusAbandoned || now.Sub(a.CreatedAt) > abandonedWindow {
			continue
		}
		if err := r.abandoned(ctx, a, now); err != nil {
			return err
		}
	}
	return r.strangers(ctx, ours, now)
}

// attempt brings one non-terminal attempt in line with Bitkub.
func (r *Reconciler) attempt(ctx context.Context, a domain.Attempt, now time.Time) error {
	if a.BitkubOrderID == "" && a.Status == domain.StatusSubmitting && now.Sub(a.CreatedAt) < submitGrace {
		return nil
	}
	info, found, err := r.lookup(ctx, a)
	if err != nil {
		return err
	}
	if !found {
		if a.Status != domain.StatusSubmitting {
			return nil // an unknown attempt stays unknown (buys blocked) until found or abandoned by the user
		}
		if err := r.Store.UpdateAttempt(ctx, a.ID, domain.StatusUnknown, "", "uncertain"); err != nil {
			return err
		}
		return r.mismatch(ctx, now, a.ID, domain.MismatchMissingOnBitkub, string(a.Status), "none", "local set to unknown")
	}
	if err := r.Exec.ApplyInfo(ctx, a.ID, info); err != nil {
		return err
	}
	if info.Status != a.Status {
		return r.mismatch(ctx, now, a.ID, domain.MismatchStatusDiffers, string(a.Status), string(info.Status), "local set to "+string(info.Status))
	}
	return nil
}

// abandoned checks whether an abandoned attempt's order exists after all; if so Bitkub's status wins, which
// makes it count toward the budget again.
func (r *Reconciler) abandoned(ctx context.Context, a domain.Attempt, now time.Time) error {
	info, found, err := r.lookup(ctx, a)
	if err != nil || !found {
		return err
	}
	if err := r.Exec.ApplyInfo(ctx, a.ID, info); err != nil {
		return err
	}
	return r.mismatch(ctx, now, a.ID, domain.MismatchAppearedAfterAbandon, string(a.Status), string(info.Status), "local set to "+string(info.Status))
}

// lookup reads the attempt's order from Bitkub: by its Bitkub ID, else by client ID in open orders, else in
// history (research D10).
func (r *Reconciler) lookup(ctx context.Context, a domain.Attempt) (domain.ExchangeOrder, bool, error) {
	id := a.BitkubOrderID
	if id == "" {
		open, err := r.Ex.OpenOrders(ctx, a.Coin)
		if err != nil {
			return domain.ExchangeOrder{}, false, fmt.Errorf("open orders %s: %w", a.Coin, err)
		}
		for _, o := range open {
			if o.ClientID == a.ID {
				id = o.ID
			}
		}
	}
	if id == "" {
		hist, err := r.Ex.History(ctx, a.Coin, a.CreatedAt)
		if err != nil {
			return domain.ExchangeOrder{}, false, fmt.Errorf("history %s: %w", a.Coin, err)
		}
		o, ok := execution.MatchHistory(hist, a)
		if !ok {
			return domain.ExchangeOrder{}, false, nil
		}
		id = o.ID
	}
	info, err := r.Ex.OrderInfo(ctx, a.Coin, a.Side, id)
	if err != nil {
		return domain.ExchangeOrder{}, false, fmt.Errorf("order info %s: %w", id, err)
	}
	if info.ID == "" {
		info.ID = id
	}
	return info, true, nil
}

// strangers records open Bitkub orders on the coin set that no local attempt knows (unknown_on_bitkub), once each.
func (r *Reconciler) strangers(ctx context.Context, ours map[string]bool, now time.Time) error {
	coins, err := r.Positions.Coins(ctx)
	if err != nil {
		return err
	}
	if r.reported == nil {
		r.reported = map[string]bool{}
	}
	for _, c := range coins {
		open, err := r.Ex.OpenOrders(ctx, c)
		if err != nil {
			return fmt.Errorf("open orders %s: %w", c, err)
		}
		for _, o := range open {
			if ours[o.ID] || (o.ClientID != "" && ours[o.ClientID]) || r.reported[o.ID] {
				continue
			}
			v := fmt.Sprintf("%s %s %s @ %s #%s", c, o.Side, o.Amount, o.Rate, o.ID)
			if err := r.mismatch(ctx, now, "", domain.MismatchUnknownOnBitkub, "none", v, "recorded only; placed outside this app"); err != nil {
				return err
			}
			r.reported[o.ID] = true
		}
	}
	return nil
}

func (r *Reconciler) mismatch(ctx context.Context, now time.Time, attemptID string, kind domain.MismatchKind, local, bitkub, resolution string) error {
	return r.Store.SaveMismatch(ctx, domain.Mismatch{ID: execution.UUID(), DetectedAt: now, AttemptID: attemptID, Kind: kind,
		LocalValue: local, BitkubValue: bitkub, Resolution: resolution})
}
