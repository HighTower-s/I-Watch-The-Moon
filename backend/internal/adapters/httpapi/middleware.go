package httpapi

import (
	"io/fs"
	"net/http"
	"strings"
)

// openBeforeConnect are the only /api routes usable before a key is verified (FR-003, http-api.md rules).
var openBeforeConnect = map[string]bool{"/api/connect": true, "/api/state": true, "/api/disconnect": true}

// RequireConnected answers 401 not_connected for every /api/* route except the three above until a key is
// verified (Principle II: nothing acts without a verified session).
func RequireConnected(h *Holder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") && !openBeforeConnect[r.URL.Path] && !h.Connected() {
				writeError(w, http.StatusUnauthorized, "not_connected")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Handler is the whole server: the localhost guard around /api (behind RequireConnected) and the embedded UI.
func (s *Server) Handler(ui fs.FS, listen string) http.Handler {
	root := http.NewServeMux()
	root.Handle("/api/", RequireConnected(s.Holder)(s.Routes()))
	root.Handle("/", IndexHandler(ui, s.Holder.PageToken()))
	return Guard(listen, s.Holder.PageToken())(root)
}
