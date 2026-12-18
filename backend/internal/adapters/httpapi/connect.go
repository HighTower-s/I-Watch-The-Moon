package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/domain"
	"moon/internal/secret"
)

// BalanceSource is the part of the exchange the connect step needs. The Bitkub client satisfies it.
type BalanceSource interface {
	Balances(ctx context.Context) ([]domain.Balance, error)
}

// Server holds what the /api handlers share.
type Server struct {
	Holder   *Holder
	Balances BalanceSource
	// SetCreds gives the exchange client the key pair, or zero Secrets to forget it.
	SetCreds func(key, sec secret.Secret)
	// Now defaults to time.Now.
	Now func() time.Time

	// Trader and Symbols enable the order routes; leave Trader nil and /api/preview and /api/orders do not exist.
	Trader     Trader
	Symbols    SymbolSource
	PreviewTTL time.Duration
	// Store enables GET /api/history and GET /api/mismatches.
	Store domain.Store
	// Abandon enables POST /api/attempts/{id}/resolve.
	Abandon Abandoner
	// Orders enables GET /api/orders/open and POST /api/orders/{id}/cancel.
	Orders OrderBook

	// Reconcile, when set, runs after connect and every ReconcileEvery until disconnect.
	Reconcile      Reconciler
	ReconcileEvery time.Duration

	connectMu sync.Mutex
	recStop   func()
	pv        previews
}

// Routes is the /api mux (contracts/http-api.md). Later phases add routes here.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/connect", s.connect)
	mux.HandleFunc("POST /api/disconnect", s.disconnect)
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("GET /api/balances", s.balances)
	s.registerOrderRoutes(mux)
	s.registerOpenOrderRoutes(mux)
	mux.HandleFunc("POST /api/kill-switch", s.killSwitch)
	if s.Store != nil {
		mux.HandleFunc("GET /api/history", s.history)
		mux.HandleFunc("GET /api/mismatches", s.mismatches)
	}
	if s.Abandon != nil {
		mux.HandleFunc("POST /api/attempts/{id}/resolve", s.resolve)
	}
	return mux
}

type balanceJSON struct {
	Currency  string `json:"currency"`
	Available string `json:"available"`
	Reserved  string `json:"reserved"`
	Total     string `json:"total"`
}

func balancesJSON(bs []domain.Balance) []balanceJSON {
	out := make([]balanceJSON, 0, len(bs))
	for _, b := range bs {
		out = append(out, balanceJSON{b.Currency, b.Available.String(), b.Reserved.String(), b.Total.String()})
	}
	return out
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

// exchangeFailure maps an exchange error to a Thai error body. Only known Bitkub codes are passed on; any other
// error text (which could carry anything) is replaced by the generic verify_failed.
func exchangeFailure(w http.ResponseWriter, err error) {
	var xe *domain.ExchangeError
	switch {
	case errors.As(err, &xe) && xe.Code == "rate_limited":
		writeError(w, http.StatusTooManyRequests, xe.Code)
	case errors.As(err, &xe):
		writeError(w, http.StatusBadRequest, xe.Code)
	default:
		writeError(w, http.StatusBadGateway, "verify_failed")
	}
}

func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	var in struct {
		APIKey              string          `json:"api_key"`
		APISecret           string          `json:"api_secret"`
		NoWithdrawConfirmed bool            `json:"no_withdraw_confirmed"`
		BudgetTHB           decimal.Decimal `json:"budget_thb"`
		PerOrderMaxTHB      decimal.Decimal `json:"per_order_max_thb"`
		MaxOrders           int             `json:"max_orders"`
		DryRun              bool            `json:"dry_run"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request") // never echo the decoder's text
		return
	}
	key, sec := secret.New(in.APIKey), secret.New(in.APISecret)
	in.APIKey, in.APISecret = "", ""

	// D7: the API cannot report a key's permissions, so the user attests to "no withdrawal".
	if !in.NoWithdrawConfirmed {
		writeError(w, http.StatusBadRequest, "no_withdraw_unconfirmed")
		return
	}
	p := Params{Budget: in.BudgetTHB, PerOrderMax: in.PerOrderMaxTHB, MaxOrders: in.MaxOrders, DryRun: in.DryRun}
	if p.Validate() != nil {
		writeError(w, http.StatusBadRequest, "invalid_session")
		return
	}
	if !key.IsSet() || !sec.IsSet() {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}

	s.connectMu.Lock()
	defer s.connectMu.Unlock()
	if s.Holder.Connected() {
		writeError(w, http.StatusConflict, "already_connected")
		return
	}
	s.SetCreds(key, sec)
	bs, err := s.Balances.Balances(r.Context())
	if err != nil {
		s.SetCreds(secret.Secret{}, secret.Secret{})
		exchangeFailure(w, err)
		return
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	if err := s.Holder.Connect(p, key, sec, now()); err != nil {
		s.SetCreds(secret.Secret{}, secret.Secret{})
		writeError(w, http.StatusBadRequest, "invalid_session")
		return
	}
	s.startReconcile()
	writeJSON(w, map[string]any{"connected": true, "balances": balancesJSON(bs)})
}

func (s *Server) disconnect(w http.ResponseWriter, _ *http.Request) {
	s.connectMu.Lock()
	s.stopReconcile()
	s.Holder.Disconnect()
	s.SetCreds(secret.Secret{}, secret.Secret{})
	s.connectMu.Unlock()
	writeJSON(w, map[string]any{"connected": false})
}

func (s *Server) state(w http.ResponseWriter, _ *http.Request) { writeJSON(w, s.Holder) }

func (s *Server) balances(w http.ResponseWriter, r *http.Request) {
	bs, err := s.Balances.Balances(r.Context())
	if err != nil {
		exchangeFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"balances": balancesJSON(bs)})
}
