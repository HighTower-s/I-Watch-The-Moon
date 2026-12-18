package secret

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const raw = "s3cr3t-value-123"

func TestSecretNeverPrints(t *testing.T) {
	s := New(raw)
	type wrap struct {
		Key Secret `json:"key"`
	}
	b, err := json.Marshal(wrap{s})
	if err != nil {
		t.Fatal(err)
	}
	outs := []string{
		s.String(), s.GoString(), string(b),
		fmt.Sprint(s), fmt.Sprintf("%v %+v %#v %s %q %x", s, s, s, s, s, s),
		fmt.Sprint(wrap{s}), fmt.Sprintf("%+v", &wrap{s}),
		fmt.Errorf("bad: %w", errors.New(fmt.Sprint(s))).Error(),
	}
	for _, o := range outs {
		if strings.Contains(o, raw) || strings.Contains(o, "73336372") { // hex of the value's start
			t.Errorf("secret leaked: %q", o)
		}
	}
	if s.Reveal() != raw {
		t.Error("Reveal must return the value")
	}
}

func TestHandlerRedacts(t *testing.T) {
	var buf bytes.Buffer
	l := slog.New(NewHandler(&buf, slog.LevelDebug))
	l.Info("connect", "api_key", raw, "api_secret", raw, "wrapped", New(raw), "x_moon_token", raw,
		slog.Group("g", slog.String("password", raw)), "coin", "BTC")
	out := buf.String()
	if strings.Contains(out, raw) {
		t.Fatalf("leaked: %s", out)
	}
	if !strings.Contains(out, "coin=BTC") || !strings.Contains(out, "msg=connect") {
		t.Fatalf("normal fields lost: %s", out)
	}
}
