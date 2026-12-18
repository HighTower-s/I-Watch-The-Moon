package httpapi

import (
	"encoding/json"
	"net/http"
)

// killSwitch turns the kill switch on or off (FR-012). It blocks new orders at once; cancels stay available.
// /api/state reports it as kill_switch.
func (s *Server) killSwitch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On *bool `json:"on"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.On == nil { // turning it off must be an explicit {"on":false}
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	s.Holder.SetKillSwitch(*in.On)
	writeJSON(w, map[string]any{"kill_switch": s.Holder.KillSwitch()})
}
