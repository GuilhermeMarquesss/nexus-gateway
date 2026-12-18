package breaker

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestLifecycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var c, other Circuit
		begin := func(c *Circuit) func(Outcome) {
			t.Helper()
			done, ok := c.Acquire()
			if !ok {
				t.Fatal("unexpected rejection")
			}
			return done
		}
		blocked := func() {
			t.Helper()
			if _, ok := c.Acquire(); ok {
				t.Fatal("expected rejection")
			}
		}
		stale := begin(&c)
		begin(&c)(Failure)
		begin(&c)(Success)
		for range threshold {
			begin(&c)(Failure)
		}
		stale(Success)
		blocked()
		begin(&other)(Success)
		time.Sleep(cooldown - time.Nanosecond)
		blocked()
		time.Sleep(time.Nanosecond)
		trial := begin(&c)
		blocked()
		trial(Failure)
		blocked()
		time.Sleep(cooldown)
		begin(&c)(Canceled)
		begin(&c)(Success)
		a, b := begin(&c), begin(&c)
		a(Success)
		b(Success)
	})
}
