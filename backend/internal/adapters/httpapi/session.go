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

// Holder is the in-memory session (Principle XI): credentials, limits, kill switch, page token.
// It implements domain.Session. Nothing here is written anywhere. Not connected means fail closed:
// kill switch on, zero budget, zero orders.
type Holder struct {
	spent func() decimal.Decimal
	token string

	mu          sync.RWMutex
	connected   bool
	connectedAt time.Time
	p           Params
	key, sec    secret.Secret
	placed      int
	kill        bool
}

// NewHolder creates a disconnected holder with a fresh page token. spent computes Session.spent_thb; main wires
// it to risk.Spent over attempts loaded from the Store (a function because risk lands in Phase 4).
func NewHolder(spent func() decimal.Decimal) (*Holder, error) {
	tok, err := NewToken()
	if err != nil {
		return nil, err
	}
	return &Holder{spent: spent, token: tok}, nil
}

// PageToken is injected into index.html by IndexHandler and checked by Guard. Never put it in an API response.
func (h *Holder) PageToken() string { return h.token }

// Connect starts a session with already verified credentials.
func (h *Holder) Connect(p Params, key, sec secret.Secret, at time.Time) error {
	if !p.Budget.IsPositive() || !p.PerOrderMax.IsPositive() || p.MaxOrders < 1 {
		return ErrInvalidSession
	}
	if !key.IsSet() || !sec.IsSet() {
		return errors.New("missing credentials")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.connected, h.connectedAt, h.p, h.key, h.sec, h.placed, h.kill = true, at, p, key, sec, 0, false
	return nil
}

// Disconnect drops the credentials and limits from memory.
func (h *Holder) Disconnect() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.connected, h.p, h.key, h.sec, h.placed, h.kill = false, Params{}, secret.Secret{}, secret.Secret{}, 0, false
}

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

func (h *Holder) Budget() decimal.Decimal {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.p.Budget
}

func (h *Holder) PerOrderMax() decimal.Decimal {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.p.PerOrderMax
}

func (h *Holder) MaxOrders() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.p.MaxOrders
}

func (h *Holder) Spent() decimal.Decimal { return h.spent() }

func (h *Holder) OrdersPlaced() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.placed
}

func (h *Holder) KillSwitch() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.kill || !h.connected
}

func (h *Holder) DryRun() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.p.DryRun
}

func (h *Holder) SetKillSwitch(on bool) {
	h.mu.Lock()
	h.kill = on
	h.mu.Unlock()
}

// RecordOrder counts a live attempt that reached `submitting` (Session.orders_placed).
func (h *Holder) RecordOrder() {
	h.mu.Lock()
	h.placed++
	h.mu.Unlock()
}

// MarshalJSON is the /api/state view: limits and counters only, no credentials, no page token.
func (h *Holder) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Connected    bool   `json:"connected"`
		KillSwitch   bool   `json:"kill_switch"`
		DryRun       bool   `json:"dry_run"`
		BudgetTHB    string `json:"budget_thb"`
		SpentTHB     string `json:"spent_thb"`
		OrdersPlaced int    `json:"orders_placed"`
		MaxOrders    int    `json:"max_orders"`
	}{h.Connected(), h.KillSwitch(), h.DryRun(), h.Budget().String(), h.Spent().String(), h.OrdersPlaced(), h.MaxOrders()})
}

// fmt cannot call Secret.String on unexported fields, so without these `%v` of a Holder would print the key.
func (h *Holder) String() string   { return "session[redacted]" }
func (h *Holder) GoString() string { return "session[redacted]" }
