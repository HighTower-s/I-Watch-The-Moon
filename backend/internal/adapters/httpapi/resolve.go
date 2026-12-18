package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"moon/internal/core/execution"
	"moon/internal/domain"
)

// Abandoner closes an unknown attempt. core/execution's Service satisfies it.
type Abandoner interface {
	Abandon(ctx context.Context, attemptID string) error
}

// resolve abandons an `unknown` attempt. The UI shows thai.AbandonConfirmation and sends confirmed:true only
// after the user ticks it; anything else is refused.
func (s *Server) resolve(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Confirmed bool `json:"confirmed"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
	dec.DisallowUnknownFields()
	id := r.PathValue("id")
	if err := dec.Decode(&in); err != nil || !in.Confirmed || !orderIDRE.MatchString(id) {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	switch err := s.Abandon.Abandon(r.Context(), id); {
	case errors.Is(err, execution.ErrNotAbandonable):
		writeError(w, http.StatusConflict, "not_abandonable")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "data_error")
	default:
		writeJSON(w, map[string]any{"status": string(domain.StatusAbandoned)})
	}
}
