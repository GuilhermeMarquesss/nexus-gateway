# Nexus Gateway implementation checklist

At each phase boundary, run tests, record outcomes and limitations, update README and ADRs, and wait for explicit approval.

## Phase 1 — Bootstrap and forwarding
- [x] Pin the Go module and YAML dependency. Configure formatting, vet and tests in CI.
- [x] Validate a startup snapshot and reject ambiguous prefixes, unsupported policies and unsafe targets.
- [x] Route by path segment, preserve request data, generate request IDs and enforce deadlines.
- [x] Separate process health and readiness from public traffic. Drain on shutdown and log JSON.
- [x] Package two synthetic upstreams and gateway with loopback Compose ports and example environment.
- [x] Test validation, routing boundaries, forwarding, failure responses and shutdown.
- [x] Document setup, demo, threat model, trade-offs and license.
- [x] Verify Compose demo locally and record results.
- [x] Obtain approval for Phase 2.

## Phase 2 — Availability
- [x] Select healthy pool members round-robin. Return 503 when all are unavailable.
- [x] Probe with bounded deadlines and verify exclusion and recovery.
- [x] Atomically swap validated immutable snapshots and retain last good config on failure.
- [x] Exercise concurrent reload and requests with `go test -race ./...`. Document the demo and trade-offs.
- [x] Obtain approval for Phase 3.

Local verification passed with Go 1.27.5 on Windows (vet and serial tests), Linux Docker (race detector) and Compose (alternation, single failure, full outage and recovery). Hosted CI remains unverified.

## Phase 3 — Identity and quotas
- [x] Verify hashed API keys in constant time before forwarding. Test 401 and zero upstream calls.
- [x] Implement atomic Redis Lua token buckets and 429 with Retry-After across two replicas.
- [x] Test protected routes fail closed and readiness reflects required Redis availability. Update README and ADR 0003.
- [x] Obtain approval for Phase 4.

Phase 3 passed Windows vet and serial tests, Linux race tests with Redis and a two-gateway Compose outage drill. Hosted CI remains unverified.

## Phase 4 — Resilience
- [x] Implement per-target closed, open and half-open states. Test cooldown, isolation and recovery.
- [x] Bound retries to explicitly safe or idempotent requests with replayable bodies.
- [x] Harden forwarded and hop-by-hop headers and test spoofing in both directions. Document the policy in README and ADR 0004.
- [x] Obtain approval for Phase 5.

Phase 4 passed go vet and serial tests on Windows and the Linux race suite with Redis. HTTP tests covered cooldown recovery, bounded attempts, isolation and header filtering including trailers. Hosted CI remains unverified.

## Phase 5 — Observability and acceptance
- [x] Expose admin Prometheus metrics, propagate OpenTelemetry traces and provision Grafana.
- [x] Demonstrate fault injection and capture screenshots or GIF.
- [x] Compare direct and proxied k6 runs at 50/200/500 clients. Record hardware, commands, throughput, latency percentiles (50/95/99), errors and CPU.
- [x] Verify local behavior, formatting, module checksums, vet, Windows tests and Linux race tests with live Redis using a temporary Git index checkout without the original vendor directory.
- [x] Check documentation links and common credential patterns. Confirm both scrape targets and query historical data after recreating Prometheus.
- [ ] Verify hosted GitHub Actions on a remote checkout before release.

See [measurements](benchmarks/README.md) and [dashboard](docs/grafana.png). The checkout check used a temporary repository. The online Docker module download remains dependent on a trusted TLS chain. No release has been published.

- [ ] Review measured results and obtain approval before release v0.1.0 and portfolio publication.

Deferred stretch work includes JWT/JWKS, weighting, mTLS, tenant quotas and config rollback.
