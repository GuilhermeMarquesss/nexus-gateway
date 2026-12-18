# 0005 — Observability and load testing

Accepted in Phase 5.

Give each running gateway a private Prometheus registry. Reuse it across configuration reloads. Count public HTTP requests once, including rejected calls. Measure elapsed time across policy checks and all upstream attempts. Label the counter only by HTTP status. Prometheus assigns the target instance. Raw URLs, credentials, request IDs and trace IDs never become metric labels.

Expose /metrics on the existing admin listener. Prometheus samples both replicas every five seconds. Grafana provisions a read-only local dashboard with a fixed datasource UID. Process counters reset on restart. An in-flight gauge sampled every five seconds can miss short bursts. Dashboard latency is a histogram estimate for the gateway, while k6 measures externally observed HTTP duration.

OpenTelemetry extracts W3C Trace Context, creates a server span and injects its context downstream. The JSON access log includes the trace ID for correlation. Discard incoming baggage and replace invalid context. No external trace exporter or span store is configured.

Benchmark one public route through one gateway against its own single direct upstream. Keep the same mock and path to isolate the forwarding path. An initial run showed excessive socket churn. A dedicated transport retains up to 512 idle connections per origin, 1024 in total, across requests and reloads. These are idle limits. They do not bound active concurrency. Review memory and file descriptor budgets before increasing them.

See [measurements and reproduction](../../benchmarks/README.md).
