package httpapi

import (
	"context"
	"testing"
	"time"

	"moon/internal/core/execution"
	"moon/internal/domain"
	"moon/internal/testutil"
)

type fakeAbandoner struct {
	ids []string
	err error
}

func (f *fakeAbandoner) Abandon(_ context.Context, id string) error {
	f.ids = append(f.ids, id)
	return f.err
}

func TestResolveNeedsConfirmationAndOnlyUnknown(t *testing.T) {
	r := newRig(t)
	ab := &fakeAbandoner{}
	r.srv.Abandon = ab
	for _, b := range []string{``, `{}`, `{"confirmed":false}`, `{"confirmed":true,"x":1}`} {
		if w := r.call("POST", "/api/attempts/a1/resolve", b); w.Code != 400 {
			t.Fatalf("%q: %d", b, w.Code)
		}
	}
	if len(ab.ids) != 0 {
		t.Fatal("abandoned without confirmation")
	}
	if w := r.call("POST", "/api/attempts/a1/resolve", `{"confirmed":true}`); w.Code != 200 || body(t, w)["status"] != "abandoned" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	ab.err = execution.ErrNotAbandonable
	if w := r.call("POST", "/api/attempts/a2/resolve", `{"confirmed":true}`); w.Code != 409 || errCode(t, w) != "not_abandonable" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestMismatchesListNewestFirstWithThaiKind(t *testing.T) {
	r := newRig(t)
	st := testutil.NewFakeStore()
	r.srv.Store = st
	t0 := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	_ = st.SaveMismatch(context.Background(), domain.Mismatch{ID: "m1", DetectedAt: t0, AttemptID: "a1", Kind: domain.MismatchStatusDiffers, LocalValue: "open", BitkubValue: "filled"})
	_ = st.SaveMismatch(context.Background(), domain.Mismatch{ID: "m2", DetectedAt: t0, Kind: domain.MismatchUnknownOnBitkub})
	w := r.call("GET", "/api/mismatches", "")
	ms := body(t, w)["mismatches"].([]any)
	first, second := ms[0].(map[string]any), ms[1].(map[string]any)
	if len(ms) != 2 || first["id"] != "m2" || second["bitkub_value"] != "filled" || first["kind_th"] == "เกิดข้อผิดพลาดที่ไม่คาดคิด" || second["kind_th"] == "" {
		t.Fatalf("mismatches = %v", ms)
	}
}
