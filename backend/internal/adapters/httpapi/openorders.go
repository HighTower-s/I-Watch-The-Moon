package httpapi

import (
	"context"
	"net/http"
	"regexp"

	"moon/internal/core/positions"
	"moon/internal/domain"
)

// OrderBook lists open orders and cancels one. core/positions satisfies it.
type OrderBook interface {
	Open(ctx context.Context) ([]positions.Order, error)
	CancelOrder(ctx context.Context, orderID string) (domain.Status, error)
}

var orderIDRE = regexp.MustCompile(`^[0-9A-Za-z_-]{1,64}$`)

// registerOpenOrderRoutes adds the open-orders and cancel routes. Neither checks the kill switch (FR-012).
func (s *Server) registerOpenOrderRoutes(mux *http.ServeMux) {
	if s.Orders == nil {
		return
	}
	mux.HandleFunc("GET /api/orders/open", s.openOrders)
	mux.HandleFunc("POST /api/orders/{id}/cancel", s.cancelOrder)
}

type openOrderJSON struct {
	ID     string  `json:"id"`
	Coin   string  `json:"coin"`
	Side   string  `json:"side"`
	Price  string  `json:"price"`
	Amount string  `json:"amount"` // THB for a buy, coin for a sell (B6)
	Filled *string `json:"filled"` // null when Bitkub could not say
	Status string  `json:"status"`
}

func (s *Server) openOrders(w http.ResponseWriter, r *http.Request) {
	list, err := s.Orders.Open(r.Context())
	if err != nil {
		exchangeFailure(w, err)
		return
	}
	out := make([]openOrderJSON, 0, len(list))
	for _, o := range list {
		j := openOrderJSON{ID: o.ID, Coin: o.Coin, Side: string(o.Side), Price: o.Rate.String(), Amount: o.Amount.String(), Status: string(o.Status)}
		if o.FilledKnown {
			f := o.Filled.String()
			j.Filled = &f
		}
		out = append(out, j)
	}
	writeJSON(w, map[string]any{"orders": out})
}

func (s *Server) cancelOrder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !orderIDRE.MatchString(id) {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	st, err := s.Orders.CancelOrder(r.Context(), id)
	if err != nil {
		exchangeFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"status": string(st)})
}
