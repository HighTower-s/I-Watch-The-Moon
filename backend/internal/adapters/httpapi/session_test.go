package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
	"moon/internal/secret"
)

const (
	apiKey    = "AKEY-do-not-leak-0001"
	apiSecret = "ASECRET-do-not-leak-0002"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func params() Params {
	return Params{Budget: d("1000"), PerOrderMax: d("200"), MaxOrders: 5, DryRun: true}
}

func connected(t *testing.T) *Holder {
	t.Helper()
	h, err := NewHolder(func() decimal.Decimal { return d("12.5") }, func() int { return 3 })
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Connect(params(), secret.New(apiKey), secret.New(apiSecret), time.Now()); err != nil {
		t.Fatal(err)
	}
	return h
}

var _ domain.Session = (*Holder)(nil)

func TestHolderImplementsSession(t *testing.T) {
	h := connected(t)
	if !h.Budget().Equal(d("1000")) || !h.PerOrderMax().Equal(d("200")) || h.MaxOrders() != 5 ||
		!h.Spent().Equal(d("12.5")) || h.OrdersPlaced() != 3 || h.KillSwitch() || !h.DryRun() || !h.ReconciledAt().IsZero() {
		t.Fatal("session values wrong")
	}
	h.SetKillSwitch(true)
	if !h.KillSwitch() {
		t.Fatal("SetKillSwitch did not stick")
	}
}

func TestReconciledAtIsZeroSinceConnect(t *testing.T) {
	h := connected(t)
	at := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	h.SetReconciledAt(at)
	if !h.ReconciledAt().Equal(at) {
		t.Fatal("SetReconciledAt did not stick")
	}
	if err := h.Connect(params(), secret.New(apiKey), secret.New(apiSecret), time.Now()); err != nil || !h.ReconciledAt().IsZero() {
		t.Fatalf("a new connect must reset reconciled_at (err %v)", err)
	}
	h.SetReconciledAt(at)
	h.Disconnect()
	if !h.ReconciledAt().IsZero() {
		t.Fatal("disconnect must reset reconciled_at")
	}
}

func TestNotConnectedFailsClosed(t *testing.T) {
	h, _ := NewHolder(func() decimal.Decimal { return decimal.Zero }, func() int { return 0 })
	if h.Connected() || !h.KillSwitch() || h.Budget().IsPositive() || h.MaxOrders() != 0 {
		t.Fatal("a disconnected holder must look like kill switch on, zero budget")
	}
	if k, s := h.Credentials(); k.IsSet() || s.IsSet() {
		t.Fatal("credentials before connect")
	}
	h = connected(t)
	h.Disconnect()
	if k, s := h.Credentials(); h.Connected() || k.IsSet() || s.IsSet() || !h.KillSwitch() {
		t.Fatal("disconnect must drop credentials")
	}
}

func TestConnectValidatesParams(t *testing.T) {
	bad := []Params{
		{Budget: d("0"), PerOrderMax: d("1"), MaxOrders: 1},
		{Budget: d("-5"), PerOrderMax: d("1"), MaxOrders: 1},
		{Budget: d("10"), PerOrderMax: d("0"), MaxOrders: 1},
		{Budget: d("10"), PerOrderMax: d("1"), MaxOrders: 0},
	}
	for i, p := range bad {
		h, _ := NewHolder(func() decimal.Decimal { return decimal.Zero }, func() int { return 0 })
		if err := h.Connect(p, secret.New("k"), secret.New("s"), time.Now()); !errors.Is(err, ErrInvalidSession) || h.Connected() {
			t.Errorf("case %d: err=%v connected=%v", i, err, h.Connected())
		}
	}
	h, _ := NewHolder(func() decimal.Decimal { return decimal.Zero }, func() int { return 0 })
	if err := h.Connect(params(), secret.Secret{}, secret.New("s"), time.Now()); err == nil {
		t.Error("empty key accepted")
	}
}

func TestSessionShowsNoSecret(t *testing.T) {
	h := connected(t)
	b, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	slog.New(secret.NewHandler(&sb, slog.LevelDebug)).Info("x", "session", h, "h", fmt.Sprint(h))
	k, s := h.Credentials()
	for _, out := range []string{string(b), sb.String(), fmt.Sprintf("%v %+v %#v", h, h, h), fmt.Sprint(k, s)} {
		for _, leak := range []string{apiKey, apiSecret, h.PageToken()} {
			if strings.Contains(out, leak) {
				t.Fatalf("leaked %q in %s", leak, out)
			}
		}
	}
	var state map[string]any
	if err := json.Unmarshal(b, &state); err != nil || state["connected"] != true || state["budget_thb"] != "1000" {
		t.Fatalf("state JSON = %s (%v)", b, err)
	}
	if spent, _ := state["spent_thb"].(string); spent != "12.5" {
		t.Fatalf("spent_thb = %v", state["spent_thb"])
	}
	if _, has := state["max_orders"].(float64); !has {
		t.Fatalf("max_orders = %v", state["max_orders"])
	}
}

// Principle XI: credentials live in memory only.
func TestNothingIsWrittenToDisk(t *testing.T) {
	dir := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	t.Setenv("TMPDIR", dir)
	t.Setenv("TEMP", dir)
	t.Setenv("TMP", dir)

	h := connected(t)
	_, _ = json.Marshal(h)
	h.Disconnect()
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("session wrote %d file(s) to disk", len(entries))
	}

	f, err := parser.ParseFile(token.NewFileSet(), old+"/session.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, imp := range f.Imports {
		switch imp.Path.Value {
		case `"os"`, `"io/ioutil"`, `"database/sql"`, `"net/http"`:
			t.Errorf("session.go imports %s; it must not touch disk, database or network", imp.Path.Value)
		}
	}
}

func TestPageTokenIsStablePerHolderAndRandomAcrossHolders(t *testing.T) {
	a, _ := NewHolder(func() decimal.Decimal { return decimal.Zero }, func() int { return 0 })
	b, _ := NewHolder(func() decimal.Decimal { return decimal.Zero }, func() int { return 0 })
	if a.PageToken() == "" || a.PageToken() != a.PageToken() || a.PageToken() == b.PageToken() {
		t.Fatal("token not stable/random")
	}
}
