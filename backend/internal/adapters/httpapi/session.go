package httpapi

import (
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/secret"
)

// ErrInvalidSession: budget, per-order max or max orders is out of range (data-model.md Session).
var ErrInvalidSession = errors.New("invalid session parameters")

// Params are the limits the user sets at connect time. All are required.
type Params struct {
	Budget      decimal.Decimal // Session.budget_thb, > 0
	PerOrderMax decimal.Decimal // Session.per_order_max_thb, > 0
	MaxOrders   int             // Session.max_orders, >= 1
	DryRun      bool
}

// Validate checks the ranges in data-model.md Session: budget > 0, per-order max > 0, max orders >= 1.
func (p Params) Validate() error {
	if !p.Budget.IsPositive() || !p.PerOrderMax.IsPositive() || p.MaxOrders < 1 {
		return ErrInvalidSession
	}
	return nil
}

// Holder is the in-memory session (Principle XI): credentials, limits, kill switch, page token.
// It implements domain.Session. Nothing here is written anywhere. Not connected means fail closed:
// kill switch on, zero budget, zero orders.
type Holder struct {
	spent  func() decimal.Decimal
	placed func() int
	token  string

	mu          sync.RWMutex
	connected   bool
	connectedAt time.Time
	p           Params
	key, sec    secret.Secret
	reconciled  time.Time
	kill        bool
}

// NewHolder creates a disconnected holder with a fresh page token. spent and placed compute Session.spent_thb and
// Session.orders_placed; main wires them to risk.Spent and risk.OrdersPlaced over attempts loaded from the Store
// (functions because risk lands in Phase 4).
func NewHolder(spent func() decimal.Decimal, placed func() int) (*Holder, error) {
	tok, err := NewToken()
	if err != nil {
		return nil, err
	}
	return &Holder{spent: spent, placed: placed, token: tok}, nil
}

// PageToken is injected into index.html by IndexHandler and checked by Guard. Never put it in an API response.
func (h *Holder) PageToken() string { return h.token }

// Connect starts a session with already verified credentials.
func (h *Holder) Connect(p Params, key, sec secret.Secret, at time.Time) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if !key.IsSet() || !sec.IsSet() {
		return errors.New("missing credentials")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.connected, h.connectedAt, h.p, h.key, h.sec, h.reconciled, h.kill = true, at, p, key, sec, time.Time{}, false
	return nil
}

// Disconnect drops the credentials and limits from memory.
func (h *Holder) Disconnect() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.connected, h.connectedAt, h.p, h.key, h.sec, h.reconciled, h.kill = false, time.Time{}, Params{}, secret.Secret{}, secret.Secret{}, time.Time{}, false
}

// ConnectedAt is when the current session began; zero when not connected.
func (h *Holder) ConnectedAt() time.Time {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.connectedAt
}

// Connected reports whether a verified key is held and a session is running.
func (h *Holder) Connected() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.connected
}

// Credentials returns the key pair for the exchange adapter. They are Secrets, so they still print as [redacted].
func (h *Holder) Credentials() (key, sec secret.Secret) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.key, h.sec
}

// Budget implements domain.Session.
func (h *Holder) Budget() decimal.Decimal {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.p.Budget
}

// PerOrderMax implements domain.Session.
func (h *Holder) PerOrderMax() decimal.Decimal {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.p.PerOrderMax
}

// MaxOrders implements domain.Session.
func (h *Holder) MaxOrders() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.p.MaxOrders
}

// Spent implements domain.Session.
func (h *Holder) Spent() decimal.Decimal { return h.spent() }

// OrdersPlaced implements domain.Session.
func (h *Holder) OrdersPlaced() int { return h.placed() }

// ReconciledAt implements domain.Session.
func (h *Holder) ReconciledAt() time.Time {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.reconciled
}

// SetReconciledAt is called after each successful reconciliation run.
func (h *Holder) SetReconciledAt(t time.Time) {
	h.mu.Lock()
	h.reconciled = t
	h.mu.Unlock()
}

// KillSwitch implements domain.Session.
func (h *Holder) KillSwitch() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.kill || !h.connected
}

// DryRun implements domain.Session.
func (h *Holder) DryRun() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.p.DryRun
}

// SetKillSwitch turns the kill switch on or off (FR-012).
func (h *Holder) SetKillSwitch(on bool) {
	h.mu.Lock()
	h.kill = on
	h.mu.Unlock()
}

// MarshalJSON is the /api/state view: limits and counters only, no credentials, no page token.
func (h *Holder) MarshalJSON() ([]byte, error) {
	var reconciled *string
	if t := h.ReconciledAt(); !t.IsZero() {
		s := t.UTC().Format(time.RFC3339)
		reconciled = &s
	}
	return json.Marshal(struct {
		Connected    bool    `json:"connected"`
		KillSwitch   bool    `json:"kill_switch"`
		DryRun       bool    `json:"dry_run"`
		BudgetTHB    string  `json:"budget_thb"`
		SpentTHB     string  `json:"spent_thb"`
		OrdersPlaced int     `json:"orders_placed"`
		MaxOrders    int     `json:"max_orders"`
		ReconciledAt *string `json:"reconciled_at"`
	}{h.Connected(), h.KillSwitch(), h.DryRun(), h.Budget().String(), h.Spent().String(), h.OrdersPlaced(), h.MaxOrders(), reconciled})
}

// fmt cannot call Secret.String on unexported fields, so without these `%v` of a Holder would print the key.
func (h *Holder) String() string { return "session[redacted]" }

// GoString redacts the session, like String.
func (h *Holder) GoString() string { return "session[redacted]" }
