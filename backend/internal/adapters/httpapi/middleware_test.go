package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireConnected(t *testing.T) {
	r := newRig(t)
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	h := RequireConnected(r.h)(inner)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	for _, p := range []string{"/api/balances", "/api/symbols", "/api/preview", "/api/orders", "/api/orders/open",
		"/api/orders/1/cancel", "/api/kill-switch", "/api/attempts/1/resolve", "/api/history", "/api/mismatches", "/api/nothing", "/api/connect/x"} {
		w := get(p)
		if w.Code != 401 || errCode(t, w) != "not_connected" {
			t.Errorf("%s before connect: %d %s", p, w.Code, w.Body)
		}
	}
	for _, p := range []string{"/api/connect", "/api/state", "/api/disconnect", "/", "/index.html", "/_next/x.js"} {
		if w := get(p); w.Code != 200 {
			t.Errorf("%s must pass before connect: %d", p, w.Code)
		}
	}
	r.call("POST", "/api/connect", connectBody(nil))
	if w := get("/api/balances"); w.Code != 200 {
		t.Errorf("after connect: %d", w.Code)
	}
}
