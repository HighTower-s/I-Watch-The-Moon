package httpapi

import "testing"

func TestKillSwitchOnBlocksPreviewAndOffRestores(t *testing.T) {
	o := newOrderRig(t)
	o.preview() // connects
	if w := o.call("POST", "/api/kill-switch", `{"on":true}`); w.Code != 200 || body(t, w)["kill_switch"] != true {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if body(t, o.call("GET", "/api/state", ""))["kill_switch"] != true {
		t.Fatal("state does not show the kill switch")
	}
	if w := o.call("POST", "/api/preview", `{"coin":"BTC","side":"sell","all":true}`); w.Code != 403 || errCode(t, w) != "kill_switch_on" {
		t.Fatalf("sell preview with kill switch: %d %s", w.Code, w.Body)
	}
	for _, b := range []string{`{}`, `{"on":"no"}`, ``} {
		if w := o.call("POST", "/api/kill-switch", b); w.Code != 400 {
			t.Fatalf("%q: %d", b, w.Code)
		}
	}
	if w := o.call("POST", "/api/kill-switch", `{"on":false}`); w.Code != 200 || body(t, w)["kill_switch"] != false {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	o.preview()
}
