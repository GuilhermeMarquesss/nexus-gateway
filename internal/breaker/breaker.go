// Package breaker limits calls to a failing upstream origin.
package breaker

import (
	"sync"
	"time"
)

const (
	threshold = 3
	cooldown  = 10 * time.Second
)

type state uint8

const (
	closed state = iota
	open
	halfOpen
)

// Circuit's zero value is closed. No lock is held during network I/O.
type Circuit struct {
	mu         sync.Mutex
	state      state
	failures   int
	until      time.Time
	generation uint64
}

type Outcome uint8

const (
	Success Outcome = iota
	Failure
	Canceled
)

// Acquire reserves the sole half-open trial after cooldown.
// A successful acquisition must be completed exactly once.
func (c *Circuit) Acquire() (finish func(Outcome), ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch c.state {
	case open:
		if time.Now().Before(c.until) {
			return nil, false
		}
		c.state = halfOpen
	case halfOpen:
		return nil, false
	}
	generation := c.generation
	return func(result Outcome) { c.complete(generation, result) }, true
}

func (c *Circuit) complete(generation uint64, result Outcome) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Ignore calls started before a previous trip.
	if generation != c.generation {
		return
	}
	if result == Canceled {
		if c.state == halfOpen {
			c.state = open
		}
		return
	}
	if result == Success {
		c.failures = 0
		c.state = closed
		return
	}
	c.failures++
	if c.state == halfOpen || c.failures >= threshold {
		c.generation++
		c.state = open
		c.until = time.Now().Add(cooldown)
	}
}
