package httpapi

import (
	"context"
	"time"
)

// Reconciler is core/reconciliation's Run.
type Reconciler interface {
	Run(ctx context.Context) error
}

// startReconcile runs reconciliation once now and then every ReconcileEvery until stopReconcile (FR-014). After
// each run it sets Session.reconciled_at: the run time on success, zero on any error, so buys are blocked until
// the next success. Caller holds connectMu.
func (s *Server) startReconcile() {
	if s.Reconcile == nil {
		return
	}
	s.stopReconcile()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.recStop = func() { cancel(); <-done }
	go func() {
		defer close(done)
		t := time.NewTicker(s.ReconcileEvery)
		defer t.Stop()
		for {
			s.reconcileOnce(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

func (s *Server) reconcileOnce(ctx context.Context) {
	runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	err := s.Reconcile.Run(runCtx)
	if ctx.Err() != nil {
		return // stopped by disconnect: the session is gone, leave its reconciled_at alone
	}
	if err != nil {
		s.Holder.SetReconciledAt(time.Time{})
		return
	}
	s.Holder.SetReconciledAt(s.now())
}

// stopReconcile stops the runner and waits for a run in progress to end. Caller holds connectMu.
func (s *Server) stopReconcile() {
	if s.recStop != nil {
		s.recStop()
		s.recStop = nil
	}
}
