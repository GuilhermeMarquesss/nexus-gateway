package integration

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTelemetry(t *testing.T) {
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	const parent = "00-" + traceID + "-00f067aa0ba902b7-01"
	g := gatewayFor(t, func(w http.ResponseWriter, r *http.Request) {
		value := r.Header.Get("Traceparent")
		if !strings.HasPrefix(value, "00-"+traceID+"-") || value == parent || !strings.HasSuffix(value, "-01") {
			t.Errorf("unexpected trace context %q", value)
		}
		if r.Header.Get("Baggage") != "" {
			t.Error("unexpected baggage")
		}
		w.WriteHeader(204)
	})
	req := httptest.NewRequest("GET", "/api/customer-123", nil)
	req.Header.Set("Traceparent", parent)
	req.Header.Set("Baggage", "private=test")
	w := httptest.NewRecorder()
	g.ServeHTTP(w, req)
	if w.Code != 204 || request(g, "/metrics").Code != 404 {
		t.Fatal("public endpoints")
	}
	metrics := httptest.NewRecorder()
	g.Metrics().ServeHTTP(metrics, httptest.NewRequest("GET", "/metrics", nil))
	body := metrics.Body.String()
	for _, want := range []string{`nexus_requests_total{status="204"} 1`, `nexus_requests_total{status="404"} 1`, "nexus_request_duration_seconds_count 2", "nexus_requests_in_flight 0"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(body, "customer-123") || strings.Contains(body, traceID) {
		t.Fatal("unbounded metric label")
	}
}
