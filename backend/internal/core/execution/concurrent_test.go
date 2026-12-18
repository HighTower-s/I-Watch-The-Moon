package execution

import (
	"context"
	"sync"
	"testing"
	"time"

	"moon/internal/domain"
)

// goClock fires AfterFunc in a real goroutine after a real delay, like the production clock, so -race sees the TTL
// cancel run beside Place.
type goClock struct {
	now   time.Time
	delay time.Duration
}

func (c goClock) Now() time.Time                         { return c.now }
func (c goClock) After(d time.Duration) <-chan time.Time { return time.After(d) }
func (c goClock) AfterFunc(_ time.Duration, f func())    { time.AfterFunc(c.delay, f) }

func TestConcurrentConfirmsPlaceOneOrder(t *testing.T) {
	e := newEnv(t)
	e.svc.Clock = goClock{now: start, delay: time.Hour} // the TTL must not cancel the order mid-test
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.svc.Place(context.Background(), Request{Coin: "BTC", AmountTHB: d("100")}, d("100")); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := len(e.ex.Placed); n != 1 {
		t.Fatalf("%d orders were sent, want 1", n)
	}
}

func TestRealTimerCancelsInItsOwnGoroutine(t *testing.T) {
	e := newEnv(t)
	e.svc.Clock = goClock{now: start, delay: time.Millisecond}
	e.ex.Info = domain.ExchangeOrder{ID: "777", Status: domain.StatusCancelled, Rate: d("100"), Amount: d("100"), Filled: d("40")}
	e.place()
	status := func() domain.Status { // through the store's lock: the TTL goroutine writes concurrently
		as, _ := e.store.Attempts(context.Background(), 0, time.Time{})
		return as[0].Status
	}
	for i := 0; i < 200 && status() != domain.StatusCancelled; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	e.svc.Wait()
	fills, _ := e.store.Fills(context.Background(), "attempt-1")
	if status() != domain.StatusCancelled || e.calls("Cancel") != 1 || len(fills) != 1 {
		t.Fatalf("status %s calls %v fills %v", status(), e.ex.Calls, fills)
	}
}
