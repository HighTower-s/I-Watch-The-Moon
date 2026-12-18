// Package positions lists the user's open Bitkub orders and finds one to cancel (FR-011, research D18).
// It imports only domain, the standard library and decimal.
package positions

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"moon/internal/domain"
)

// Order is an open Bitkub order. Bitkub's open-orders list has no filled amount, so Filled comes from OrderInfo;
// FilledKnown is false when that lookup failed.
type Order struct {
	domain.ExchangeOrder
	FilledKnown bool
}

// Service reads open orders over the coin set. Cancel is execution.Service.Cancel.
type Service struct {
	Ex     domain.Exchange
	Store  domain.Store
	Cancel func(ctx context.Context, coin string, side domain.Side, orderID string) (domain.Status, error)
}

// Coins is the coin set (D18): coins with a non-terminal local attempt plus coins with a non-zero total balance
// (reserved coins sit in open sells), sorted. Orders on any other coin are visible only through balances.
func (s Service) Coins(ctx context.Context) ([]string, error) {
	set := map[string]bool{}
	atts, err := s.Store.NonTerminal(ctx)
	if err != nil {
		return nil, fmt.Errorf("attempts: %w", err)
	}
	for _, a := range atts {
		set[strings.ToUpper(a.Coin)] = true
	}
	bs, err := s.Ex.Balances(ctx)
	if err != nil {
		return nil, fmt.Errorf("balances: %w", err)
	}
	for _, b := range bs {
		if c := strings.ToUpper(b.Currency); c != "THB" && b.Total.IsPositive() {
			set[c] = true
		}
	}
	out := make([]string, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Strings(out)
	return out, nil
}

func (s Service) list(ctx context.Context) ([]domain.ExchangeOrder, error) {
	coins, err := s.Coins(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.ExchangeOrder
	for _, c := range coins {
		os, err := s.Ex.OpenOrders(ctx, c)
		if err != nil {
			return nil, err
		}
		out = append(out, os...)
	}
	return out, nil
}

// Open lists open orders with their filled amount. shortcut: one OrderInfo call per open order; fine for the few
// orders one user keeps open, batch or cache it if that grows.
func (s Service) Open(ctx context.Context) ([]Order, error) {
	os, err := s.list(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Order, 0, len(os))
	for _, o := range os {
		v := Order{ExchangeOrder: o}
		if info, err := s.Ex.OrderInfo(ctx, o.Coin, o.Side, o.ID); err == nil {
			v.Filled, v.Status, v.FilledKnown = info.Filled, info.Status, true
		}
		out = append(out, v)
	}
	return out, nil
}

// CancelOrder finds orderID among the open orders (Bitkub's cancel needs its coin and side) and cancels it.
// An order not in the list answers bitkub_21, Bitkub's own "cannot cancel".
func (s Service) CancelOrder(ctx context.Context, orderID string) (domain.Status, error) {
	os, err := s.list(ctx)
	if err != nil {
		return "", err
	}
	for _, o := range os {
		if o.ID == orderID {
			return s.Cancel(ctx, o.Coin, o.Side, o.ID)
		}
	}
	return "", &domain.ExchangeError{Code: "bitkub_21", Message: "order not open"}
}
