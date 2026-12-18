package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const tok = "tok-abc123"

func setup() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("pong")) })
	fsys := fstest.MapFS{"index.html": {Data: []byte(`<meta name="moon-token" content="` + TokenPlaceholder + `">`)}}
	root := http.NewServeMux()
	root.Handle("/api/", api)
	root.Handle("/", IndexHandler(fsys, tok))
	return Guard("127.0.0.1:8787", tok)(root)
}

func do(method, host, origin, token, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.Host = host
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if token != "" {
		r.Header.Set("X-Moon-Token", token)
	}
	w := httptest.NewRecorder()
	setup().ServeHTTP(w, r)
	return w
}

func wantCode(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", w.Code, status, w.Body)
	}
	if code == "" {
		return
	}
	var b struct{ Code, MessageTh string }
	var raw map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("body not JSON: %s", w.Body)
	}
	b.Code, b.MessageTh = raw["code"], raw["message_th"]
	if b.Code != code || b.MessageTh == "" {
		t.Fatalf("body = %v, want code %s with Thai text", raw, code)
	}
}

func TestHost(t *testing.T) {
	for _, h := range []string{"evil.com", "evil.com:8787", "127.0.0.1", "127.0.0.1:9999", "localhost", "localhost:9999",
		"127.0.0.1:8787.evil.com", "[::1]:8787", "0.0.0.0:8787"} {
		wantCode(t, do("GET", h, "", "", "/api/ping"), 403, "bad_host")
	}
	for _, h := range []string{"127.0.0.1:8787", "localhost:8787"} {
		wantCode(t, do("GET", h, "", "", "/api/ping"), 200, "")
	}
}

func TestOriginOnUnsafeMethods(t *testing.T) {
	for _, m := range []string{"POST", "DELETE"} {
		for _, o := range []string{"", "null", "http://evil.com", "http://127.0.0.1:9999", "https://127.0.0.1:8787", "http://localhost.evil.com:8787"} {
			wantCode(t, do(m, "127.0.0.1:8787", o, tok, "/api/ping"), 403, "bad_origin")
		}
		wantCode(t, do(m, "127.0.0.1:8787", "http://127.0.0.1:8787", tok, "/api/ping"), 200, "")
		wantCode(t, do(m, "localhost:8787", "http://localhost:8787", tok, "/api/ping"), 200, "")
	}
	// Origin must match the Host the request used, not just any allowed host.
	wantCode(t, do("POST", "127.0.0.1:8787", "http://localhost:8787", tok, "/api/ping"), 403, "bad_origin")
	// A GET needs no Origin.
	wantCode(t, do("GET", "127.0.0.1:8787", "", "", "/api/ping"), 200, "")
}

func TestTokenOnUnsafeMethods(t *testing.T) {
	for _, m := range []string{"POST", "DELETE"} {
		for _, bad := range []string{"", "wrong", tok + "x", tok[:len(tok)-1]} {
			wantCode(t, do(m, "127.0.0.1:8787", "http://127.0.0.1:8787", bad, "/api/ping"), 403, "bad_token")
		}
	}
}

func TestOtherUnsafeMethodsAreGuardedToo(t *testing.T) {
	wantCode(t, do("PUT", "127.0.0.1:8787", "", "", "/api/ping"), 403, "bad_origin")
	wantCode(t, do("PATCH", "127.0.0.1:8787", "", "", "/api/ping"), 403, "bad_origin")
}

func TestIndexGetsTokenAndNothingElseDoes(t *testing.T) {
	w := do("GET", "127.0.0.1:8787", "", "", "/")
	wantCode(t, w, 200, "")
	if !strings.Contains(w.Body.String(), `content="`+tok+`"`) || strings.Contains(w.Body.String(), TokenPlaceholder) {
		t.Fatalf("index = %s", w.Body)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if api := do("GET", "127.0.0.1:8787", "", "", "/api/ping"); strings.Contains(api.Body.String(), tok) {
		t.Fatal("API response contains the token")
	}
	// Raw index.html must not leak the placeholder or token either: it redirects to "/".
	if raw := do("GET", "127.0.0.1:8787", "", "", "/index.html"); strings.Contains(raw.Body.String(), tok) {
		t.Fatal("/index.html served the token without the guard's path")
	}
}

func TestNewTokenIsRandomAndLong(t *testing.T) {
	a, err := NewToken()
	b, _ := NewToken()
	if err != nil || len(a) < 32 || a == b {
		t.Fatalf("tokens %q %q err %v", a, b, err)
	}
}
