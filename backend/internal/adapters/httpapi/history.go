package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"moon/internal/core/risk"
	"moon/internal/domain"
	"moon/internal/thai"
)

type attemptJSON struct {
	ID            string     `json:"id"`
	CreatedAt     string     `json:"created_at"`
	Coin          string     `json:"coin"`
	Side          string     `json:"side"`
	AmountTHB     string     `json:"amount_thb"`
	AmountCoin    string     `json:"amount_coin"`
	Price         string     `json:"price"`
	DryRun        bool       `json:"dry_run"`
	BitkubOrderID string     `json:"bitkub_order_id,omitempty"`
	Status        string     `json:"status"`
	Code          string     `json:"code,omitempty"`
	MessageTH     string     `json:"message_th,omitempty"`
	Risk          []riskJSON `json:"risk"`
}

// history lists attempts newest first with their guard results (US7). Query: limit (1-200, default 50) and
// before (RFC 3339 created_at of the last row seen, for the next page).
func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	limit, before := 50, time.Time{}
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			writeError(w, http.StatusBadRequest, "bad_request")
			return
		}
		limit = n
	}
	if v := r.URL.Query().Get("before"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request")
			return
		}
		before = t
	}
	atts, err := s.Store.Attempts(r.Context(), limit, before)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "data_error")
		return
	}
	out := make([]attemptJSON, 0, len(atts))
	for _, a := range atts {
		rs, err := s.Store.RiskResults(r.Context(), a.ID) // shortcut: one query per row; fine at 200 rows of local SQLite
		if err != nil {
			writeError(w, http.StatusInternalServerError, "data_error")
			return
		}
		out = append(out, toAttemptJSON(a, rs))
	}
	writeJSON(w, map[string]any{"attempts": out})
}

func toAttemptJSON(a domain.Attempt, rs []domain.RiskResult) attemptJSON {
	j := attemptJSON{ID: a.ID, CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339Nano), Coin: a.Coin, Side: string(a.Side),
		AmountTHB: a.AmountTHB.String(), AmountCoin: a.AmountCoin.String(), Price: a.Price.String(), DryRun: a.DryRun,
		BitkubOrderID: a.BitkubOrderID, Status: string(a.Status), Risk: make([]riskJSON, 0, len(rs))}
	if a.RejectReason != "" {
		j.Code, j.MessageTH = a.RejectReason, thai.Must(a.RejectReason)
	}
	for _, x := range rs {
		rj := riskJSON{Check: string(x.Check), Passed: x.Passed, Detail: x.Detail}
		if !x.Passed {
			rj.MessageTH = thai.Must(risk.ReasonCode(x))
		}
		j.Risk = append(j.Risk, rj)
	}
	return j
}
