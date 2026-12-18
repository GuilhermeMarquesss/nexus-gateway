package proxy

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"nexus.local/gateway/internal/breaker"
)

type origin struct {
	url     url.URL
	circuit breaker.Circuit
}

type pool struct {
	targets []*origin
	healthy atomic.Pointer[[]*origin]
	next    atomic.Uint64
}

var client = &http.Client{
	Timeout:       time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func probe(ctx context.Context, origin url.URL) bool {
	origin.Path = "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin.String(), nil)
	if err != nil {
		return false
	}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	_, err = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	return err == nil && res.StatusCode/100 == 2
}

// Probe each distinct origin once per cycle, even when routes share it.
func (s *snapshot) check(ctx context.Context) {
	results := map[*origin]*bool{}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 16)
	for _, target := range s.origins {
		ok := new(bool)
		results[target] = ok
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		wg.Go(func() {
			defer func() { <-slots }()
			*ok = probe(ctx, target.url)
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return
	}
	for _, p := range s.pools {
		var available []*origin
		for _, target := range p.targets {
			if *results[target] {
				available = append(available, target)
			}
		}
		p.healthy.Store(&available)
	}
}
