// Package telemetry owns one registry per gateway, independent of route reloads.
package telemetry

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/propagation"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type Recorder struct {
	requests *prometheus.CounterVec
	duration prometheus.Histogram
	active   prometheus.Gauge
	tracer   trace.Tracer
	handler  http.Handler
}

func New() *Recorder {
	reg := prometheus.NewRegistry()
	r := &Recorder{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "nexus_requests_total", Help: "Completed gateway requests by HTTP status."}, []string{"status"}),
		duration: prometheus.NewHistogram(prometheus.HistogramOpts{Name: "nexus_request_duration_seconds", Help: "Gateway request time including upstream attempts.", Buckets: []float64{.0005, .001, .002, .005, .01, .025, .05, .1, .25, .5, 1, 2, 5, 10}}),
		active:   prometheus.NewGauge(prometheus.GaugeOpts{Name: "nexus_requests_in_flight", Help: "Public requests currently being handled."}),
		tracer:   sdk.NewTracerProvider(sdk.WithSampler(sdk.ParentBased(sdk.NeverSample()))).Tracer("nexus.gateway"),
		handler:  promhttp.HandlerFor(reg, promhttp.HandlerOpts{}),
	}
	reg.MustRegister(r.requests, r.duration, r.active)
	return r
}

func (r *Recorder) Handler() http.Handler { return r.handler }

func (r *Recorder) Start(req *http.Request) (context.Context, trace.Span) {
	r.active.Inc()
	ctx := propagation.TraceContext{}.Extract(req.Context(), propagation.HeaderCarrier(req.Header))
	return r.tracer.Start(ctx, "gateway", trace.WithSpanKind(trace.SpanKindServer))
}

func (r *Recorder) Finish(span trace.Span, status int, elapsed time.Duration) {
	r.active.Dec()
	r.duration.Observe(elapsed.Seconds())
	r.requests.WithLabelValues(strconv.Itoa(status)).Inc()
	span.End()
}

func Inject(req *http.Request) {
	req.Header.Del("Traceparent")
	req.Header.Del("Tracestate")
	req.Header.Del("Baggage")
	propagation.TraceContext{}.Inject(req.Context(), propagation.HeaderCarrier(req.Header))
}
