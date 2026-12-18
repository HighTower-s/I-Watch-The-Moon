package httpapi

import (
	"net/http"
	"time"

	"moon/internal/thai"
)

type mismatchJSON struct {
	ID          string `json:"id"`
	DetectedAt  string `json:"detected_at"`
	AttemptID   string `json:"attempt_id,omitempty"`
	Kind        string `json:"kind"`
	KindTH      string `json:"kind_th"`
	LocalValue  string `json:"local_value"`
	BitkubValue string `json:"bitkub_value"`
	Resolution  string `json:"resolution"`
}

// mismatches lists the 100 newest reconciliation mismatches (FR-014). reconciled_at is in /api/state.
func (s *Server) mismatches(w http.ResponseWriter, r *http.Request) {
	ms, err := s.Store.ListMismatches(r.Context(), 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "data_error")
		return
	}
	out := make([]mismatchJSON, 0, len(ms))
	for _, m := range ms {
		out = append(out, mismatchJSON{ID: m.ID, DetectedAt: m.DetectedAt.UTC().Format(time.RFC3339), AttemptID: m.AttemptID,
			Kind: string(m.Kind), KindTH: thai.Must("mismatch_" + string(m.Kind)), LocalValue: m.LocalValue,
			BitkubValue: m.BitkubValue, Resolution: m.Resolution})
	}
	writeJSON(w, map[string]any{"mismatches": out})
}
