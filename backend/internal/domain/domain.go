// Package domain holds the types and errors shared by core and adapters (data-model.md).
// All money and quantities are decimal.Decimal, never floats (Principle VIII).
package domain

import (
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// Side is an order side: buy or sell.
type Side string

// The two order sides, as Bitkub spells them.
const (
	Buy  Side = "buy"
	Sell Side = "sell"
)

// Status is OrderAttempt.status.
type Status string

// Attempt statuses (data-model.md OrderAttempt.status). Rejected is a guard refusal: nothing was sent.
const (
	StatusRejected        Status = "rejected"
	StatusSubmitting      Status = "submitting"
	StatusOpen            Status = "open"
	StatusPartiallyFilled Status = "partially_filled"
	StatusFilled          Status = "filled"
	StatusCancelled       Status = "cancelled"
	StatusFailed          Status = "failed"
	StatusUnknown         Status = "unknown"
	StatusAbandoned       Status = "abandoned"
	// StatusSimulated is a dry-run attempt: the whole path ran but nothing was sent to Bitkub (research D6).
	StatusSimulated Status = "simulated"
)

// NonTerminal lists the statuses that can still change on Bitkub.
var NonTerminal = []Status{StatusSubmitting, StatusOpen, StatusPartiallyFilled, StatusUnknown}

// Attempt is one confirmed order attempt (table attempts).
type Attempt struct {
	ID            string // client order ID (UUID)
	CreatedAt     time.Time
	Coin          string // e.g. "BTC"
	Side          Side
	AmountTHB     decimal.Decimal // buys
	AmountCoin    decimal.Decimal // sells
	Price         decimal.Decimal
	DryRun        bool
	BitkubOrderID string // empty until known
	Status        Status
	RejectReason  string // English code; empty if none
	UpdatedAt     time.Time
}

// Check is a RiskResult.check.
type Check string

// The risk guard checks (Principle II), in the order they are recorded.
const (
	CheckKillSwitch        Check = "kill_switch"
	CheckBudget            Check = "budget"
	CheckPerOrderMax       Check = "per_order_max"
	CheckMaxOrders         Check = "max_orders"
	CheckMinOrder          Check = "min_order"
	CheckBalance           Check = "balance"
	CheckDuplicateInflight Check = "duplicate_inflight"
	CheckFreshData         Check = "fresh_data"
	CheckTradable          Check = "tradable"
	CheckLiquidity         Check = "liquidity"
	CheckReconciled        Check = "reconciled"
	CheckDataError         Check = "data_error"
)

// AllChecks is every RiskResult.check value.
var AllChecks = []Check{
	CheckKillSwitch, CheckBudget, CheckPerOrderMax, CheckMaxOrders, CheckMinOrder, CheckBalance,
	CheckDuplicateInflight, CheckFreshData, CheckTradable, CheckLiquidity, CheckReconciled, CheckDataError,
}

// RiskResult is one guard check outcome (table risk_results). Detail is English.
type RiskResult struct {
	AttemptID string
	Check     Check
	Passed    bool
	Detail    string
	CreatedAt time.Time
}

// Fill is one execution of an attempt (table fills).
type Fill struct {
	ID        string
	AttemptID string
	Quantity  decimal.Decimal // > 0
	Price     decimal.Decimal // > 0
	FeeTHB    decimal.Decimal // >= 0
	FilledAt  time.Time
}

// Balance is as reported by Bitkub.
type Balance struct {
	Currency  string
	Available decimal.Decimal
	Reserved  decimal.Decimal
	Total     decimal.Decimal
	FetchedAt time.Time
}

// Symbol is a THB pair's trading rules (cached 5 min by the caller).
type Symbol struct {
	Sym          string
	MinQuoteSize decimal.Decimal
	// QuantityStep is recorded as Bitkub reports it but NOT used for sizing: its meaning is unconfirmed (research H10).
	QuantityStep decimal.Decimal
	PriceStep    decimal.Decimal
	// BaseScale is the decimals of a coin quantity (symbols `base_asset_scale`; hypothesis H10).
	BaseScale int
	// QuoteScale is the decimals of a THB amount (symbols `quote_asset_scale`; hypothesis H10).
	QuoteScale int
	Tradable   bool
	FetchedAt  time.Time
}

// Ticker field names are hypothesis H8 until a public fixture confirms them.
type Ticker struct {
	Sym         string
	HighestBid  decimal.Decimal
	LowestAsk   decimal.Decimal
	QuoteVolume decimal.Decimal // 24h, THB
	FetchedAt   time.Time
}

// Quote is the best price on one side of the book.
type Quote struct {
	Price     decimal.Decimal
	FetchedAt time.Time
}

// MismatchKind is Mismatch.kind (data-model.md).
type MismatchKind string

// Mismatch kinds: Bitkub's status differs, an order Bitkub has that no attempt knows, an attempt Bitkub does not
// have, and an abandoned attempt whose order turned up after all.
const (
	MismatchStatusDiffers        MismatchKind = "status_differs"
	MismatchUnknownOnBitkub      MismatchKind = "unknown_on_bitkub"
	MismatchMissingOnBitkub      MismatchKind = "missing_on_bitkub"
	MismatchAppearedAfterAbandon MismatchKind = "appeared_after_abandon"
)

// Mismatch records a disagreement between local state and Bitkub (Principle III).
type Mismatch struct {
	ID          string
	DetectedAt  time.Time
	AttemptID   string // empty if none
	Kind        MismatchKind
	LocalValue  string
	BitkubValue string
	Resolution  string
}

// PlaceRequest is a limit order to send. Amount is THB for buys and coin for sells; Rate is the limit price.
type PlaceRequest struct {
	Coin     string
	Side     Side
	Amount   decimal.Decimal
	Rate     decimal.Decimal
	ClientID string
}

// Placed is Bitkub's answer to an accepted order: its order ID and the fee it reports.
type Placed struct {
	OrderID string
	Fee     decimal.Decimal
}

// ExchangeOrder is an order as Bitkub reports it. Status is open, partially_filled, filled or cancelled.
type ExchangeOrder struct {
	ID       string
	ClientID string // may be empty (H4)
	Coin     string
	Side     Side
	Rate     decimal.Decimal
	// Amount is the order size in Bitkub's unit: THB for a buy, coin for a sell. Filled is in the same unit.
	Amount decimal.Decimal
	Filled decimal.Decimal
	// Fee is in THB. Status may be empty when the source (order history) does not say.
	Fee    decimal.Decimal
	Status Status
	Time   time.Time
}

var (
	// ErrUncertain means an order may or may not have reached Bitkub. Never resend; look it up first (Principle VII).
	ErrUncertain = errors.New("order result uncertain")
	// ErrNotFound means the store has no attempt with that ID.
	ErrNotFound = errors.New("not found")
)

// ExchangeError is a Bitkub refusal. Code is "bitkub_<n>" (v3), "bitkub_<code>" (v4) or "rate_limited"; it is
// also the key into the Thai message table. Message never contains credentials.
type ExchangeError struct {
	Code    string
	Message string
}

// Error implements error. It carries the code and Bitkub's message, never credentials.
func (e *ExchangeError) Error() string {
	return fmt.Sprintf("exchange error %s: %s", e.Code, e.Message)
}
