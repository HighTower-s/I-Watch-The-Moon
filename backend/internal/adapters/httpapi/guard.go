// Package httpapi is the local HTTP adapter: the localhost guard, the session holder and the /api handlers.
package httpapi

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"

	"moon/internal/thai"
)

// TokenPlaceholder is what the built index.html carries until IndexHandler swaps in the real token.
// The page's <meta name="moon-token"> must use it as its content.
const TokenPlaceholder = "__MOON_TOKEN__"

// NewToken returns a random per-process page token. It is never returned by any API (D17).
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "message_th": thai.Must(code)})
}

// Guard enforces FR-021 / D17. listen is the fixed "127.0.0.1:<port>" address. Every request needs Host
// 127.0.0.1:<port> or localhost:<port>. Anything but GET, HEAD and OPTIONS also needs an Origin equal to
// http://<that host> and the right X-Moon-Token. Binding to 127.0.0.1 alone does not stop other web pages or
// DNS rebinding from reaching the API.
func Guard(listen, token string) func(http.Handler) http.Handler {
	_, port, _ := net.SplitHostPort(listen)
	allowed := map[string]bool{"127.0.0.1:" + port: true, "localhost:" + port: true}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !allowed[r.Host] {
				writeError(w, http.StatusForbidden, "bad_host")
				return
			}
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				if r.Header.Get("Origin") != "http://"+r.Host {
					writeError(w, http.StatusForbidden, "bad_origin")
					return
				}
				if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Moon-Token")), []byte(token)) != 1 {
					writeError(w, http.StatusForbidden, "bad_token")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// IndexHandler serves the embedded UI. GET / returns index.html with the token substituted; every other
// path is served as a plain file. Mount it at "/" behind Guard.
func IndexHandler(fsys fs.FS, token string) http.Handler {
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			files.ServeHTTP(w, r)
			return
		}
		page, err := fs.ReadFile(fsys, "index.html")
		if err != nil {
			http.Error(w, "UI not built", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store") // the token changes every run
		_, _ = w.Write(bytes.ReplaceAll(page, []byte(TokenPlaceholder), []byte(token)))
	})
}
