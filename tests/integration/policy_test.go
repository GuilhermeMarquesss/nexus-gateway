package integration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nexus.local/gateway/internal/proxy"
	"nexus.local/gateway/internal/ratelimit"
)

type policyFixture struct {
	key, file string
	calls     atomic.Int64
}

func fixture(t *testing.T) *policyFixture {
	f := &policyFixture{key: rand.Text(), file: filepath.Join(t.TempDir(), "config.yaml")}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			f.calls.Add(1)
			if r.Header.Get("X-API-Key") != "" {
				t.Error("key leaked")
			}
		}
		w.WriteHeader(204)
	}))
	t.Cleanup(s.Close)
	doc := fmt.Sprintf("routes:\n- {prefix: /api/private, auth: api_key, key_sha256: '%x', rate_limit: {capacity: 3, interval: 1m}, upstreams: [%s], timeout: 3s}\n- {prefix: /api/public, auth: public, upstreams: [%s], timeout: 3s}", sha256.Sum256([]byte(f.key)), s.URL, s.URL)
	if err := os.WriteFile(f.file, []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *policyFixture) gateway(t *testing.T, limiter proxy.Limiter) *proxy.Gateway {
	g, err := proxy.Open(t.Context(), f.file, limiter)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func request(g *proxy.Gateway, path string, keys ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	for _, k := range keys {
		r.Header.Add("X-API-Key", k)
	}
	w := httptest.NewRecorder()
	g.ServeHTTP(w, r)
	return w
}

func TestProtectedFailClosed(t *testing.T) {
	f := fixture(t)
	client := ratelimit.New("127.0.0.1:1", "")
	defer client.Close()
	g := f.gateway(t, client)
	for _, keys := range [][]string{nil, {""}, {"wrong"}, {f.key, f.key}} {
		w := request(g, "/api/private", keys...)
		if w.Code != 401 || w.Header().Get("X-Request-ID") == "" {
			t.Errorf("bad auth status %d", w.Code)
		}
	}
	if g.Ready() || request(g, "/api/private", f.key).Code != 503 || f.calls.Load() != 0 {
		t.Fatal("protected access during outage")
	}
	if request(g, "/api/public", f.key).Code != 204 || f.calls.Load() != 1 {
		t.Fatal("public route affected")
	}
}

func TestRedisQuota(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to an isolated Redis instance")
	}
	f := fixture(t)
	a, b := ratelimit.New(addr, ""), ratelimit.New(addr, "")
	defer a.Close()
	defer b.Close()
	gateways := []*proxy.Gateway{f.gateway(t, a), f.gateway(t, b)}
	for _, g := range gateways {
		if !g.Ready() || request(g, "/api/private", f.key).Code != 204 {
			t.Fatal("initial admission")
		}
	}
	var wg sync.WaitGroup
	var rejected atomic.Int64
	for i := range 24 {
		wg.Go(func() {
			w := request(gateways[i%2], "/api/private", f.key)
			if w.Code == 204 {
				return
			}
			retry, err := strconv.Atoi(w.Header().Get("Retry-After"))
			if w.Code != 429 || err != nil || retry < 1 || retry > 60 {
				t.Errorf("unexpected response %d retry %d", w.Code, retry)
			}
			rejected.Add(1)
		})
	}
	wg.Wait()
	if f.calls.Load() != 3 || rejected.Load() != 23 {
		t.Fatalf("admitted %d rejected %d", f.calls.Load(), rejected.Load())
	}
	key := rand.Text()
	take := func() int64 {
		wait, err := a.Take(context.Background(), key, 1, 500*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		return wait
	}
	if take() != 0 || take() != 1 {
		t.Fatal("burst limit")
	}
	time.Sleep(600 * time.Millisecond)
	if take() != 0 {
		t.Fatal("no refill")
	}
}
