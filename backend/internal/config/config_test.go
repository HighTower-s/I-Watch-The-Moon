package config

import (
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func parse(t *testing.T, s string) (Config, error) {
	t.Helper()
	return Parse(strings.NewReader(s))
}

func TestDefaults(t *testing.T) {
	c, err := parse(t, `{"fee_rate":"0.0025"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !c.FeeRate.Equal(decimal.RequireFromString("0.0025")) {
		t.Errorf("fee_rate = %s", c.FeeRate)
	}
	if c.FreshnessLimit != 10*time.Second || c.OrderTTL != 60*time.Second ||
		c.PreviewTTL != 30*time.Second || c.ReconcileInterval != 5*time.Minute || c.ReconcileMaxAge != 10*time.Minute {
		t.Errorf("duration defaults wrong: %+v", c)
	}
	if !c.MaxSpreadPct.Equal(decimal.NewFromInt(1)) || !c.MinQuoteVolumeTHB.Equal(decimal.NewFromInt(1000000)) {
		t.Errorf("liquidity defaults wrong: %s %s", c.MaxSpreadPct, c.MinQuoteVolumeTHB)
	}
	if c.Listen != "127.0.0.1:8787" {
		t.Errorf("listen = %q", c.Listen)
	}
}

func TestOverrides(t *testing.T) {
	c, err := parse(t, `{"fee_rate":"0.0025","freshness_limit":"5s","order_ttl":"90s","preview_ttl":"15s",
		"reconcile_interval":"1m","reconcile_max_age":"7m","max_spread_pct":"0.5","min_quote_volume_thb":"2000000","listen":"127.0.0.1:9000"}`)
	if err != nil {
		t.Fatal(err)
	}
	if c.FreshnessLimit != 5*time.Second || c.OrderTTL != 90*time.Second || c.PreviewTTL != 15*time.Second ||
		c.ReconcileInterval != time.Minute || c.ReconcileMaxAge != 7*time.Minute || c.Listen != "127.0.0.1:9000" ||
		!c.MaxSpreadPct.Equal(decimal.RequireFromString("0.5")) {
		t.Errorf("overrides not applied: %+v", c)
	}
}

func TestRejects(t *testing.T) {
	cases := map[string]string{
		"missing fee_rate":       `{}`,
		"zero fee_rate":          `{"fee_rate":"0"}`,
		"negative fee_rate":      `{"fee_rate":"-0.1"}`,
		"fee_rate of one":        `{"fee_rate":"1"}`,
		"listen all interfaces":  `{"fee_rate":"0.0025","listen":"0.0.0.0:8787"}`,
		"listen empty host":      `{"fee_rate":"0.0025","listen":":8787"}`,
		"listen hostname":        `{"fee_rate":"0.0025","listen":"localhost:8787"}`,
		"listen lan address":     `{"fee_rate":"0.0025","listen":"192.168.1.5:8787"}`,
		"listen no port":         `{"fee_rate":"0.0025","listen":"127.0.0.1"}`,
		"listen port zero":       `{"fee_rate":"0.0025","listen":"127.0.0.1:0"}`,
		"bad duration":           `{"fee_rate":"0.0025","order_ttl":"soon"}`,
		"zero duration":          `{"fee_rate":"0.0025","freshness_limit":"0s"}`,
		"negative duration":      `{"fee_rate":"0.0025","preview_ttl":"-5s"}`,
		"negative spread":        `{"fee_rate":"0.0025","max_spread_pct":"-1"}`,
		"negative volume":        `{"fee_rate":"0.0025","min_quote_volume_thb":"-1"}`,
		"unknown field":          `{"fee_rate":"0.0025","api_key":"x"}`,
		"not json":               `fee_rate=0.0025`,
		"trailing data":          `{"fee_rate":"0.0025"} {}`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parse(t, in); err == nil {
				t.Errorf("expected an error for %s", in)
			}
		})
	}
}

// Principle XI: a config file must never be a place for secrets, so a key in it is refused
// rather than silently ignored, and the error must not echo the value.
func TestSecretLookingFieldIsRefusedWithoutEchoingValue(t *testing.T) {
	_, err := parse(t, `{"fee_rate":"0.0025","api_secret":"SUPERSECRETVALUE"}`)
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "SUPERSECRETVALUE") {
		t.Errorf("error leaks the value: %v", err)
	}
}
