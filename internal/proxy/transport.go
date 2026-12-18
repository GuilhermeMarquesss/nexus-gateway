package proxy

import (
	"context"
	"errors"
	"net/http"

	"nexus.local/gateway/internal/breaker"
)

var errUnavailable = errors.New("no available upstream")

// Keep idle upstream connections across requests and route reloads.
// A small idle pool creates bursts of short-lived sockets under load.
var upstreamTransport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns = 1024
	t.MaxIdleConnsPerHost = 512
	return t
}()

// RoundTrip retries before ReverseProxy commits any final response.
// Both attempts share a deadline, request ID and quota charge.
func (p *pool) RoundTrip(r *http.Request) (*http.Response, error) {
	targets := *p.healthy.Load()
	if len(targets) == 0 {
		if r.Body != nil {
			r.Body.Close()
		}
		return nil, errUnavailable
	}
	start := int((p.next.Add(1) - 1) % uint64(len(targets)))
	safe := (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		(r.Body == nil || r.Body == http.NoBody) && r.ContentLength == 0
	var res *http.Response
	var err error
	attempts := 0
	for i := range targets {
		if r.Context().Err() != nil {
			break
		}
		target := targets[(start+i)%len(targets)]
		finish, ok := target.circuit.Acquire()
		if !ok {
			continue
		}
		if res != nil {
			res.Body.Close()
		}
		out := r.Clone(r.Context())
		out.URL.Scheme = target.url.Scheme
		out.URL.Host = target.url.Host
		out.Host = target.url.Host
		attempts++
		res, err = upstreamTransport.RoundTrip(out)
		if res != nil {
			// The transport populates trailers on the original response at EOF.
			// Keep streaming its body without exposing late fields to ReverseProxy.
			clean := *res
			clean.Trailer = nil
			res = &clean
		}
		switch {
		case errors.Is(r.Context().Err(), context.Canceled):
			finish(breaker.Canceled)
		case err != nil || res.StatusCode >= 500:
			finish(breaker.Failure)
		default:
			finish(breaker.Success)
		}
		if !safe || attempts == 2 || !transient(res, err) {
			return res, err
		}
	}
	if attempts == 0 && r.Body != nil {
		r.Body.Close()
	}
	if ctxErr := r.Context().Err(); ctxErr != nil {
		if res != nil {
			res.Body.Close()
		}
		return nil, ctxErr
	}
	if attempts == 0 {
		return nil, errUnavailable
	}
	return res, err
}

func transient(res *http.Response, err error) bool {
	if err != nil {
		return !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
	}
	if res.Header.Get("Retry-After") != "" {
		return false
	}
	switch res.StatusCode {
	case 502, 503, 504:
		return true
	}
	return false
}
