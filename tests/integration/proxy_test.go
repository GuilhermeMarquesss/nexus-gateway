package integration

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nexus.local/gateway/internal/proxy"
	"os"
	"path/filepath"
)

func TestGateway(t *testing.T) {
	makeServer := func(name string) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if r.URL.Path == "/api/slow" {
				<-r.Context().Done()
				return
			}

			w.Header().Set("X-Request-ID", "spoof")
			fmt.Fprintf(w, "%s %s %s %s %s", name, r.Method, r.RequestURI, body, r.Header.Get("X-Request-ID"))
		}))
		t.Cleanup(s.Close)
		return s
	}
	a, b, dead := makeServer("a"), makeServer("b"), makeServer("dead")
	doc := fmt.Sprintf("routes:\n- {auth: public, prefix: /api/a/sub, upstreams: [%s], timeout: 2s}\n- {auth: public, prefix: /api/a, upstreams: [%s], timeout: 2s}\n- {auth: public, prefix: /api/slow, upstreams: [%s], timeout: 100ms}\n- {auth: public, prefix: /api/dead, upstreams: [%s], timeout: 2s}", b.URL, a.URL, a.URL, dead.URL)
	path := filepath.Join(t.TempDir(), "routes.yaml")
	if err := os.WriteFile(path, []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	h, err := proxy.Open(t.Context(), path, nil)
	if err != nil {
		t.Fatal(err)
	}

	dead.Close()
	for _, tc := range []struct {
		path    string
		code    int
		service string
	}{
		{"/api/a", 200, "a"}, {"/api/a/sub/item?q=1", 200, "b"}, {"/api/ab", 404, ""}, {"/api/a/../secret", 404, ""}, {"/api/a%2Fsub", 404, ""}, {"/healthz", 404, ""}, {"/api/slow", 504, ""}, {"/api/dead", 502, ""},
	} {
		r := httptest.NewRequest("POST", tc.path, strings.NewReader("payload"))
		r.Header.Set("X-Request-ID", "spoof")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		id := w.Header().Get("X-Request-ID")
		if w.Code != tc.code || len(id) != 32 || !strings.Contains(w.Body.String(), id) {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body)
		}
		if tc.code == 200 && w.Body.String() != tc.service+" POST "+tc.path+" payload "+id {
			t.Errorf("unexpected forwarding: %s", w.Body)
		}
	}
}
