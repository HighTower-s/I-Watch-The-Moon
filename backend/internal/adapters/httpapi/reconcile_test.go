package httpapi

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeReconciler struct {
	mu   sync.Mutex
	err  error
	runs int
	ran  chan struct{}
}

func (f *fakeReconciler) Run(context.Context) error {
	f.mu.Lock()
	f.runs++
	err := f.err
	f.mu.Unlock()
	f.ran <- struct{}{}
	return err
}

func (f *fakeReconciler) set(err error) { f.mu.Lock(); f.err = err; f.mu.Unlock() }

// waitRun waits for the next run, then for the runner to mark reconciled_at as ok says.
func waitRun(t *testing.T, f *fakeReconciler, ok func() bool) {
	t.Helper()
	select {
	case <-f.ran:
	case <-time.After(5 * time.Second):
		t.Fatal("reconciliation did not run")
	}
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("reconciled_at not set as expected after the run")
		}
	}
}

func TestReconcileRunnerSuccessAllowsBuysErrorBlocksThem(t *testing.T) {
	r := newRig(t)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	r.srv.Now = func() time.Time { return now }
	f := &fakeReconciler{ran: make(chan struct{})}
	r.srv.Reconcile, r.srv.ReconcileEvery = f, 30*time.Millisecond

	if w := r.call("POST", "/api/connect", connectBody(nil)); w.Code != 200 {
		t.Fatalf("connect: %d %s", w.Code, w.Body)
	}
	waitRun(t, f, func() bool { return r.h.ReconciledAt().Equal(now) }) // the run right after connect

	f.set(errors.New("bitkub down"))
	waitRun(t, f, func() bool { return r.h.ReconciledAt().IsZero() }) // a failed run blocks buys

	f.set(nil)
	done := make(chan struct{})
	go func() { // drain runs while disconnect waits for the runner to stop
		for {
			select {
			case <-f.ran:
			case <-done:
				return
			}
		}
	}()
	r.call("POST", "/api/disconnect", "")
	close(done)
	f.mu.Lock()
	n := f.runs
	f.mu.Unlock()
	time.Sleep(100 * time.Millisecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.runs != n {
		t.Fatal("reconciliation kept running after disconnect")
	}
}
