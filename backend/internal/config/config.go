// Package config loads the non-secret runtime settings. API keys never live here (Principle XI).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/shopspring/decimal"
)

// Config holds the settings in specs/001-live-trading-core/data-model.md (Config).
type Config struct {
	// FeeRate is the Bitkub fee as a fraction (0.0025 = 0.25%). The API docs do not state it, so there is no default.
	FeeRate decimal.Decimal
	// FreshnessLimit is the oldest market data a buy may use (hypothesis H1).
	FreshnessLimit time.Duration
	// OrderTTL is how long an unfilled limit order lives before the client cancels it (hypothesis H2).
	OrderTTL time.Duration
	// PreviewTTL is how long a preview can be confirmed (hypothesis H9).
	PreviewTTL time.Duration
	// ReconcileInterval is the period of the periodic reconciliation with Bitkub.
	ReconcileInterval time.Duration
	// ReconcileMaxAge is how old the last reconciliation may be before buys are blocked (hypothesis; default 2 x ReconcileInterval).
	ReconcileMaxAge time.Duration
	// MaxSpreadPct is the widest (ask-bid)/ask, in percent, a coin may have to count as liquid (hypothesis H7).
	MaxSpreadPct decimal.Decimal
	// MinQuoteVolumeTHB is the smallest 24h THB volume a coin may have to count as liquid (hypothesis H7).
	MinQuoteVolumeTHB decimal.Decimal
	// Listen is the bind address; the host must be 127.0.0.1 (Principle XI, FR-016).
	Listen string
}

// file mirrors the JSON file. Pointers distinguish "absent" from zero.
type file struct {
	FeeRate           *decimal.Decimal `json:"fee_rate"`
	FreshnessLimit    *string          `json:"freshness_limit"`
	OrderTTL          *string          `json:"order_ttl"`
	PreviewTTL        *string          `json:"preview_ttl"`
	ReconcileInterval *string          `json:"reconcile_interval"`
	ReconcileMaxAge   *string          `json:"reconcile_max_age"`
	MaxSpreadPct      *decimal.Decimal `json:"max_spread_pct"`
	MinQuoteVolumeTHB *decimal.Decimal `json:"min_quote_volume_thb"`
	Listen            *string          `json:"listen"`
}

// Load reads and validates the config file at path.
func Load(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config: %w", err)
	}
	defer f.Close()
	return Parse(f)
}

// Parse reads and validates a config. Unknown fields are refused so a secret pasted into the file is
// noticed instead of ignored; the error names the field, never its value (Principle XI).
func Parse(r io.Reader) (Config, error) {
	var in file
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Config{}, errors.New("parse config: unexpected data after the JSON object")
	}

	c := Config{
		FreshnessLimit:    10 * time.Second,
		OrderTTL:          60 * time.Second,
		PreviewTTL:        30 * time.Second,
		ReconcileInterval: 5 * time.Minute,
		MaxSpreadPct:      decimal.NewFromInt(1),
		MinQuoteVolumeTHB: decimal.NewFromInt(1000000),
		Listen:            "127.0.0.1:8787",
	}

	if in.FeeRate == nil {
		return Config{}, errors.New("fee_rate is required (copy it from https://www.bitkub.com/fee/cryptocurrency)")
	}
	c.FeeRate = *in.FeeRate
	if !c.FeeRate.IsPositive() || c.FeeRate.GreaterThanOrEqual(decimal.NewFromInt(1)) {
		return Config{}, errors.New("fee_rate must be greater than 0 and less than 1")
	}

	for _, d := range []struct {
		name string
		in   *string
		out  *time.Duration
	}{
		{"freshness_limit", in.FreshnessLimit, &c.FreshnessLimit},
		{"order_ttl", in.OrderTTL, &c.OrderTTL},
		{"preview_ttl", in.PreviewTTL, &c.PreviewTTL},
		{"reconcile_interval", in.ReconcileInterval, &c.ReconcileInterval},
		{"reconcile_max_age", in.ReconcileMaxAge, &c.ReconcileMaxAge},
	} {
		if d.in == nil {
			continue
		}
		v, err := time.ParseDuration(*d.in)
		if err != nil || v <= 0 {
			return Config{}, fmt.Errorf("%s must be a positive duration such as \"10s\"", d.name)
		}
		*d.out = v
	}

	if in.ReconcileMaxAge == nil {
		c.ReconcileMaxAge = 2 * c.ReconcileInterval
	}

	if in.MaxSpreadPct != nil {
		c.MaxSpreadPct = *in.MaxSpreadPct
	}
	if c.MaxSpreadPct.IsNegative() {
		return Config{}, errors.New("max_spread_pct must not be negative")
	}
	if in.MinQuoteVolumeTHB != nil {
		c.MinQuoteVolumeTHB = *in.MinQuoteVolumeTHB
	}
	if c.MinQuoteVolumeTHB.IsNegative() {
		return Config{}, errors.New("min_quote_volume_thb must not be negative")
	}

	if in.Listen != nil {
		c.Listen = *in.Listen
	}
	if err := checkListen(c.Listen); err != nil {
		return Config{}, err
	}
	return c, nil
}

// checkListen refuses anything but 127.0.0.1:<port>. Principle XI: the server must not be reachable from the network.
func checkListen(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen must look like 127.0.0.1:8787: %w", err)
	}
	if host != "127.0.0.1" {
		return errors.New("listen host must be exactly 127.0.0.1")
	}
	if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
		return errors.New("listen port must be between 1 and 65535")
	}
	return nil
}
