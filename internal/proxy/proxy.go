package proxy

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"strconv"
	"time"

	"nexus.local/gateway/internal/auth"
	"nexus.local/gateway/internal/config"
	"nexus.local/gateway/internal/routing"
	"nexus.local/gateway/internal/telemetry"
)

const requestID = "X-Request-ID"

type credentialKey struct{}

type Limiter interface {
	Ready() bool
	Take(context.Context, string, int, time.Duration) (int64, error)
}

func build(routes []config.Route, limiter Limiter, previous *snapshot, metrics *telemetry.Recorder) *snapshot {
	s := &snapshot{origins: make(map[string]*origin), pools: map[string]*pool{}}
	table := routing.Table{}
	for _, route := range routes {
		if route.Policy != nil {
			s.requiresRedis = true
		}
		pool := &pool{}
		s.pools[route.Prefix] = pool
		for _, target := range route.Targets {
			key := target.String()
			o := s.origins[key]
			if o == nil && previous != nil {
				o = previous.origins[key]
			}
			if o == nil {
				o = &origin{url: target}
			}
			s.origins[key] = o
			pool.targets = append(pool.targets, o)
		}
		rp := &httputil.ReverseProxy{
			Transport:      pool,
			Rewrite:        rewrite,
			ModifyResponse: cleanResponse,
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				status := http.StatusBadGateway
				switch {
				case errors.Is(err, context.DeadlineExceeded):
					status = http.StatusGatewayTimeout
				case errors.Is(err, errUnavailable):
					status = http.StatusServiceUnavailable
					w.Header().Set("Retry-After", "2")
				}
				fail(w, status)
			},
		}
		table[route.Prefix] = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if route.Policy != nil && !authorize(w, r, route, limiter) {
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), route.Timeout)
			defer cancel()
			rp.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	s.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ctx, span := metrics.Start(r)
		r = r.WithContext(ctx)
		var b [16]byte
		rand.Read(b[:])
		id := hex.EncodeToString(b[:])
		w.Header().Set(requestID, id)
		r.Header.Set(requestID, id)
		out := &response{ResponseWriter: w, id: id}
		defer func() {
			metrics.Finish(span, out.status, time.Since(start))
			slog.Info("request", "trace_id", span.SpanContext().TraceID().String(), "request_id", id, "method", r.Method, "status", out.status, "duration_ms", time.Since(start).Milliseconds())
		}()
		if _, ok := r.Trailer["X-Api-Key"]; ok {
			fail(out, 400)
			return
		}
		credential := auth.Extract(r.Header)
		h := table.Match(r.URL.Path)
		if h == nil || r.URL.RawPath != "" {
			fail(out, 404)
			return
		}
		h.ServeHTTP(out, r.WithContext(context.WithValue(r.Context(), credentialKey{}, credential)))
	})
	return s
}

type response struct {
	http.ResponseWriter
	status int
	id     string
}

func (w *response) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *response) WriteHeader(status int) {
	// This gateway only forwards final responses. ReverseProxy clears
	// response headers after informational responses, so restore the ID.
	if status < 200 {
		return
	}
	w.Header().Set(requestID, w.id)
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func fail(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": http.StatusText(status), "request_id": w.Header().Get(requestID)})
}

func authorize(w http.ResponseWriter, r *http.Request, route config.Route, limiter Limiter) bool {
	credential, _ := r.Context().Value(credentialKey{}).(auth.Credential)
	policy := route.Policy
	if !credential.Matches(policy.Digest) {
		w.Header().Set("WWW-Authenticate", `ApiKey realm="nexus"`)
		fail(w, http.StatusUnauthorized)
		return false
	}
	if limiter != nil {
		key := route.Prefix + ":" + hex.EncodeToString(policy.Digest[:])
		wait, err := limiter.Take(r.Context(), key, policy.Limit.Capacity, policy.Limit.Interval)
		if err == nil && wait == 0 {
			return true
		}
		if err == nil && wait > 0 {
			w.Header().Set("Retry-After", strconv.FormatInt(wait, 10))
			fail(w, http.StatusTooManyRequests)
			return false
		}
	}
	w.Header().Set("Retry-After", "1")
	fail(w, http.StatusServiceUnavailable)
	return false
}
