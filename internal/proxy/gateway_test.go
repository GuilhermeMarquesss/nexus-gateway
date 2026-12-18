package proxy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPoolAndReload(t *testing.T) {
	ctx := t.Context()
	var downA, downB atomic.Bool
	server := func(name string, down *atomic.Bool) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" {
				if down.Load() {
					w.WriteHeader(503)
				}
				return
			}
			fmt.Fprint(w, name)
		}))
		t.Cleanup(s.Close)
		return s
	}
	a, b := server("a", &downA), server("b", &downB)
	file := filepath.Join(t.TempDir(), "gateway.yaml")
	write := func(origins ...string) {
		doc := fmt.Sprintf("routes:\n- {auth: public, prefix: /api, upstreams: [%s], timeout: 3s}", strings.Join(origins, ", "))
		if err := os.WriteFile(file, []byte(doc), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(a.URL, b.URL)
	g, err := Open(ctx, file, nil)
	if err != nil {
		t.Fatal(err)
	}
	get := func() string {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest("GET", "/api", nil))
		if w.Code == 503 && w.Header().Get("Retry-After") == "2" {
			return "unavailable"
		}
		return w.Body.String()
	}
	check := func() {
		if err := g.refresh(ctx, file); err != nil {
			t.Fatal(err)
		}
	}
	if get()+get()+get()+get() != "abab" {
		t.Fatal("round robin")
	}
	downA.Store(true)
	check()
	if get()+get() != "bb" || !g.Ready() {
		t.Fatal("failed to exclude a")
	}
	downB.Store(true)
	check()
	if g.Ready() || get() != "unavailable" {
		t.Fatal("empty pool")
	}
	downA.Store(false)
	check()
	if !g.Ready() || get() != "a" {
		t.Fatal("recovery")
	}
	write(a.URL, a.URL)
	if g.refresh(ctx, file) == nil || get() != "a" {
		t.Fatal("invalid reload replaced live routes")
	}
	downB.Store(false)
	var readers sync.WaitGroup
	for range 6 {
		readers.Go(func() {
			for range 40 {
				if body := get(); body != "a" && body != "b" {
					t.Errorf("partial snapshot: %q", body)
					return
				}
				if !g.Ready() {
					t.Error("unexpected readiness gap")
					return
				}
			}
		})
	}
	defer readers.Wait()
	for range 10 {
		write(b.URL)
		check()
		if get() != "b" {
			t.Fatal("new route missing")
		}
		write(a.URL)
		check()
	}
}

func TestWatchPublishesNewRoutes(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer s.Close()
	file := filepath.Join(t.TempDir(), "routes.yaml")
	write := func(prefix string) {
		data := fmt.Sprintf("routes:\n- {auth: public, prefix: %s, upstreams: [%s], timeout: 2s}", prefix, s.URL)
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("/api/old")
	g, err := Open(t.Context(), file, nil)
	if err != nil {
		t.Fatal(err)
	}
	status := func(path string) int {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w.Code
	}
	if status("/api/old") != 204 {
		t.Fatal("initial route missing")
	}
	go g.Watch(t.Context(), file)
	write("/api/new")
	deadline := time.Now().Add(8 * time.Second)
	for status("/api/new") != 204 {
		if time.Now().After(deadline) {
			t.Fatal("reload timed out")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if status("/api/old") != 404 {
		t.Fatal("old route still present")
	}
}
