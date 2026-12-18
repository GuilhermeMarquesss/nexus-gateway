# Nexus Gateway — Project specification

> A self-hosted, policy-driven API gateway for resilient microservices.

Primary focus: **Go**. Status: planned, not implemented.

## Instructions for Codex / VS Code

Act as a senior engineer and implement this project incrementally. Read this entire specification before editing. Inspect the repository first; preserve existing work. Start with milestone 1 only, create a checklist in `TASKS.md`, explain key decisions in `docs/adr/`, and run tests before marking tasks complete. Ask before destructive changes, adding paid services, or changing the architecture. Use English for code, commits, README and technical documentation. Never invent test or benchmark results.

## Product and technical plan

Build a reverse proxy that routes requests to configured upstream pools, enforces identity and quotas, and exposes operational telemetry. Do not build a generic CRUD API.

**Stack:** Go, standard net/http and httputil.ReverseProxy, Redis, Prometheus, OpenTelemetry, Grafana, Docker Compose. Use YAML configuration with strict validation. Use Go's standard testing package and k6 for load tests.

**Architecture:** Client → request ID → authentication → route matching → rate limiter → circuit breaker → upstream selection → reverse proxy → telemetry. Redis holds distributed quota state; configuration is an immutable snapshot swapped atomically on reload. Admin and metrics endpoints use a separate listener.

**Repository:** cmd/gateway, internal/{config,proxy,routing,auth,ratelimit,breaker,telemetry}, configs, demo/upstream, tests/integration, benchmarks, docs, deploy.

**Contracts:** `/api/*` forwards to configured services; `/healthz` checks process health; `/readyz` checks valid configuration and required dependencies; `/metrics` exports metrics. YAML routes include path prefix, upstream URLs, timeout, rate limit and authentication policy. Reject ambiguous routes and invalid schemes. Return 401, 429, 502, 503 or 504 as appropriate; include request ID and Retry-After when relevant.

**Implementation milestones:**
1. Bootstrap Go module, CI, Compose and two mock upstreams. Implement prefix routing, timeout, graceful shutdown and structured logs.
2. Add round-robin selection, active health checks and atomic configuration reload; test concurrent updates with `go test -race ./...`.
3. Add API-key authentication (hashed keys, constant-time comparison), Redis token bucket with atomic Lua script, and explicit fail-closed behavior for protected routes.
4. Implement per-upstream closed/open/half-open circuit breaker. Retry only explicitly safe/idempotent requests with replayable bodies and bounded attempts. Strip hop-by-hop headers and sanitize forwarded headers.
5. Add Prometheus metrics, trace propagation, Grafana dashboard, k6 benchmark and fault-injection demo.

**Acceptance:** two upstreams receive traffic; unhealthy upstream is removed; quota returns 429 across two gateway replicas; unauthorized requests never reach upstream; breaker recovers after cooldown; race tests pass. Benchmark direct upstream versus gateway at 50/200/500 concurrent clients; report throughput, p50/p95/p99, errors and CPU on documented hardware. No fabricated performance claims.

**Stretch:** JWT/JWKS validation, weighted routing, mTLS, per-tenant quotas, config version rollback. Do not implement custom cryptography.

## Engineering standards

- Pin dependencies using lockfiles; select compatible stable versions at implementation time.
- Provide `.env.example` without secrets, sensible local defaults, and documented setup for Windows/WSL2 or Linux.
- Use structured errors, clear module boundaries, automated tests and GitHub Actions CI.
- Bind local services to localhost by default; document threat model, dependency risks and production limitations.
- Use synthetic data; do not use employer code, credentials or confidential information.
- Add MIT license for original code, subject to dependency licenses.

## Portfolio deliverables

- English README: problem, architecture Mermaid diagram, setup, demo, tests, trade-offs and limitations.
- One reproducible demo scenario and screenshots or short GIF of the working application.
- Architecture decisions and measured results (where applicable), including reproduction commands.
- A GitHub release tagged v0.1.0 only after acceptance criteria pass.
- Portfolio card draft (publish only after implementation): **Nexus Gateway** — A self-hosted, policy-driven API gateway for resilient microservices.

## Definition of done

All MVP acceptance criteria pass locally and in CI; setup is verified from a clean checkout; documentation matches behavior; known limitations are explicit; no secrets are committed.
