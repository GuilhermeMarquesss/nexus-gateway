package integration

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nexus.local/gateway/internal/proxy"
)

func gatewayFor(t *testing.T, handlers ...http.HandlerFunc) *proxy.Gateway {
	t.Helper()
	var targets []string
	for _, handler := range handlers {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" {
				return
			}
			handler(w, r)
		}))
		t.Cleanup(s.Close)
		targets = append(targets, s.URL)
	}
	file := filepath.Join(t.TempDir(), "routes.yaml")
	doc := fmt.Sprintf("routes:\n- {auth: public, prefix: /api, upstreams: [%s], timeout: 3s}", strings.Join(targets, ","))
	if err := os.WriteFile(file, []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	g, err := proxy.Open(t.Context(), file, nil)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestBoundedAttempts(t *testing.T) {
	for _, tc := range []struct {
		name, method, body  string
		first, second, want int
		retryAfter          bool
		calls               int32
	}{
		{"fallback", "GET", "", 502, 200, 200, false, 2},
		{"head", "HEAD", "", 504, 200, 200, false, 2},
		{"two failures", "GET", "", 503, 502, 502, false, 2},
		{"respect backoff", "GET", "", 503, 200, 503, true, 1},
		{"client error", "GET", "", 400, 200, 400, false, 1},
		{"post", "POST", "", 503, 200, 503, false, 1},
		{"get with payload", "GET", "data", 502, 200, 502, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var count atomic.Int32
			upstream := func(status int) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					count.Add(1)
					if tc.retryAfter {
						w.Header().Set("Retry-After", "5")
					}
					w.WriteHeader(status)
				}
			}
			g := gatewayFor(t, upstream(tc.first), upstream(tc.second), upstream(201))
			r := httptest.NewRequest(tc.method, "/api", strings.NewReader(tc.body))
			w := httptest.NewRecorder()
			g.ServeHTTP(w, r)
			if w.Code != tc.want || count.Load() != tc.calls {
				t.Fatalf("status %d, attempts %d", w.Code, count.Load())
			}
		})
	}
}

func TestOpenCircuitSkipsHealthyProbeTarget(t *testing.T) {
	var failed atomic.Int32
	bad := func(w http.ResponseWriter, r *http.Request) { failed.Add(1); w.WriteHeader(500) }
	good := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }
	g := gatewayFor(t, bad, good)
	for _, want := range []int{500, 204, 500, 204, 500, 204, 204} {
		if got := request(g, "/api").Code; got != want {
			t.Fatalf("got %d want %d", got, want)
		}
	}
	if failed.Load() != 3 {
		t.Fatal("open circuit received traffic")
	}
	single := gatewayFor(t, bad)
	for range 3 {
		request(single, "/api")
	}
	if w := request(single, "/api"); w.Code != 503 || w.Header().Get("Retry-After") == "" {
		t.Fatal("expected rejection")
	}
}

func TestHeaderBoundary(t *testing.T) {
	spoof := func(h http.Header) {
		h.Set("Connection", "X-Hop, keep-alive")
		for _, name := range []string{"X-Hop", "Keep-Alive", "Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Forwarded-Port", "X-Real-IP", "X-Request-ID", "X-API-Key"} {
			h.Set(name, "spoof")
		}
	}
	check := func(h http.Header) {
		for name, values := range h {
			if strings.Contains(strings.Join(values, ","), "spoof") {
				t.Errorf("leaked %s", name)
			}
		}
	}
	g := gatewayFor(t, func(w http.ResponseWriter, r *http.Request) {
		check(r.Header)
		if r.Header.Get("X-Forwarded-For") != "192.0.2.10" || r.Header.Get("X-Forwarded-Proto") != "http" || r.Header.Get("X-Forwarded-Host") != "" {
			t.Errorf("forwarded fields %v", r.Header)
		}
		spoof(w.Header())
		w.Header().Set("Trailer", "X-Forwarded-For")
		fmt.Fprint(w, r.Header.Get("X-Request-ID"))
		w.Header().Set("X-Forwarded-For", "spoof")
	})
	r := httptest.NewRequest("GET", "/api", nil)
	r.RemoteAddr = "192.0.2.10:5678"
	spoof(r.Header)
	w := httptest.NewRecorder()
	g.ServeHTTP(w, r)
	check(w.Header())
	check(w.Result().Trailer)
	if w.Code != 200 || w.Body.String() != w.Header().Get("X-Request-ID") {
		t.Fatal("lost request ID")
	}
}

func TestCircuitRecovery(t *testing.T) {
	var failing atomic.Bool
	failing.Store(true)
	g := gatewayFor(t, func(w http.ResponseWriter, r *http.Request) {
		if failing.Load() {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(204)
	})
	for range 3 {
		request(g, "/api")
	}
	failing.Store(false)
	if request(g, "/api").Code != 503 {
		t.Fatal("circuit did not open")
	}
	time.Sleep(10 * time.Second)
	for range 2 {
		if got := request(g, "/api").Code; got != 204 {
			t.Fatalf("expected recovery, got %d", got)
		}
	}
}
