package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	"moon/internal/core/execution"
	"moon/internal/core/risk"
	"moon/internal/core/sizing"
	"moon/internal/domain"
	"moon/internal/thai"
)

// Trader is the part of core/execution the order routes use.
type Trader interface {
	Preview(ctx context.Context, req execution.Request) (execution.Preview, error)
	Place(ctx context.Context, req execution.Request, previewPrice decimal.Decimal) (execution.Result, error)
}

// SymbolSource lists the THB pairs. The Bitkub client satisfies it.
type SymbolSource interface {
	Symbols(ctx context.Context) ([]domain.Symbol, error)
}

// pending is a preview waiting for its confirm. It lives in memory only (data-model.md Preview).
type pending struct {
	req   execution.Request
	price decimal.Decimal
	at    time.Time

	mu   sync.Mutex // held while placing, so a repeated confirm waits and then sees the first result
	done *orderResponse
	code int
}

type previews struct {
	mu sync.Mutex
	m  map[string]*pending
}

var coinRE = regexp.MustCompile(`^[A-Z0-9]{2,10}$`)

// registerOrderRoutes adds the order routes. They exist only when a Trader is wired (T029 gate).
func (s *Server) registerOrderRoutes(mux *http.ServeMux) {
	if s.Trader == nil {
		return
	}
	mux.HandleFunc("POST /api/preview", s.preview)
	mux.HandleFunc("POST /api/orders", s.confirm)
	if s.Symbols != nil {
		mux.HandleFunc("GET /api/symbols", s.symbols)
	}
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

type riskJSON struct {
	Check     string `json:"check"`
	Passed    bool   `json:"passed"`
	Detail    string `json:"detail"`
	MessageTH string `json:"message_th,omitempty"`
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Coin       string          `json:"coin"`
		Side       string          `json:"side"`
		AmountTHB  decimal.Decimal `json:"amount_thb"`
		AmountCoin decimal.Decimal `json:"amount_coin"`
		All        bool            `json:"all"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	coin := strings.ToUpper(in.Coin)
	buyOK := in.Side == "buy" && in.AmountTHB.IsPositive() && in.AmountCoin.IsZero() && !in.All
	sellOK := in.Side == "sell" && in.AmountTHB.IsZero() && (in.AmountCoin.IsPositive() != in.All) && !in.AmountCoin.IsNegative()
	if !coinRE.MatchString(coin) || !(buyOK || sellOK) {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	if s.Holder.KillSwitch() {
		writeError(w, http.StatusForbidden, "kill_switch_on")
		return
	}
	req := execution.Request{Coin: coin, Side: domain.Side(in.Side), AmountTHB: in.AmountTHB, AmountCoin: in.AmountCoin, All: in.All}
	p, err := s.Trader.Preview(r.Context(), req)
	switch {
	case errors.Is(err, execution.ErrKillSwitchOn):
		writeError(w, http.StatusForbidden, "kill_switch_on")
		return
	case errors.Is(err, sizing.ErrBelowMin):
		writeError(w, http.StatusBadRequest, "min_order")
		return
	case err != nil:
		writeError(w, http.StatusBadGateway, "data_error")
		return
	}
	id := newPreviewID()
	s.storePreview(id, &pending{req: req, price: p.Price, at: s.now()})
	rs := make([]riskJSON, 0, len(p.Risk))
	for _, x := range p.Risk {
		j := riskJSON{Check: string(x.Check), Passed: x.Passed, Detail: x.Detail}
		if !x.Passed {
			j.MessageTH = thai.Must(risk.ReasonCode(x))
		}
		rs = append(rs, j)
	}
	writeJSON(w, map[string]any{"preview_id": id, "price": p.Price.String(), "est_coin": p.EstCoin.String(), "amount_thb": p.AmountTHB.String(),
		"est_fee_thb": p.EstFeeTHB.String(), "price_fetched_at": p.FetchedAt.UTC().Format(time.RFC3339Nano), "risk": rs})
}

func newPreviewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// storePreview keeps the preview and drops expired ones. shortcut: no size cap, a single local user makes
// previews by hand; add one if this ever faces more than that.
func (s *Server) storePreview(id string, p *pending) {
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	if s.pv.m == nil {
		s.pv.m = map[string]*pending{}
	}
	for k, v := range s.pv.m {
		if s.now().Sub(v.at) > s.PreviewTTL {
			delete(s.pv.m, k)
		}
	}
	s.pv.m[id] = p
}

type orderResponse struct {
	AttemptID     string `json:"attempt_id"`
	Status        string `json:"status"`
	BitkubOrderID string `json:"bitkub_order_id,omitempty"`
	Code          string `json:"code,omitempty"`
	MessageTH     string `json:"message_th,omitempty"`
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PreviewID string `json:"preview_id"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	if s.Holder.KillSwitch() {
		writeError(w, http.StatusForbidden, "kill_switch_on")
		return
	}
	s.pv.mu.Lock()
	p := s.pv.m[in.PreviewID]
	if p != nil && s.now().Sub(p.at) > s.PreviewTTL && p.done == nil { // a confirmed preview keeps answering its first result
		delete(s.pv.m, in.PreviewID)
		p = nil
	}
	s.pv.mu.Unlock()
	if p == nil {
		writeError(w, http.StatusBadRequest, "preview_expired")
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.done == nil {
		// A closed browser tab must not cancel an order half-way through being sent.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 90*time.Second)
		defer cancel()
		res, err := s.Trader.Place(ctx, p.req, p.price)
		if err != nil && res.Status == "" {
			writeError(w, http.StatusInternalServerError, "data_error") // nothing was sent; the error text stays out of the response
			return
		}
		p.done, p.code = responseFor(res)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(p.code)
	_ = json.NewEncoder(w).Encode(p.done)
}

// responseFor maps a Result to its body and HTTP status: 403 for a guard rejection, 400 for a Bitkub refusal,
// 200 otherwise (open, filled, simulated, and unknown, which says so in Thai).
func responseFor(res execution.Result) (*orderResponse, int) {
	o := &orderResponse{AttemptID: res.AttemptID, Status: string(res.Status), BitkubOrderID: res.BitkubOrderID}
	code := http.StatusOK
	switch res.Status {
	case domain.StatusRejected:
		code = http.StatusForbidden
	case domain.StatusFailed:
		code = http.StatusBadRequest
	}
	if res.Reason != "" {
		o.Code, o.MessageTH = res.Reason, thai.Must(res.Reason)
	}
	return o, code
}

func (s *Server) symbols(w http.ResponseWriter, r *http.Request) {
	list, err := s.Symbols.Symbols(r.Context())
	if err != nil {
		exchangeFailure(w, err)
		return
	}
	type item struct {
		Coin         string `json:"coin"`
		MinQuoteSize string `json:"min_quote_size"`
		Tradable     bool   `json:"tradable"`
	}
	out := make([]item, 0, len(list))
	for _, sy := range list {
		out = append(out, item{strings.ToUpper(strings.TrimSuffix(sy.Sym, "_thb")), sy.MinQuoteSize.String(), sy.Tradable})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Coin < out[j].Coin })
	writeJSON(w, map[string]any{"symbols": out})
}
