# 0002 — Healthy pools and live configuration

Accepted in Phase 2. Supersedes the single-origin, restart and readiness decisions in ADR 0001.

An orders replica can fail while the gateway and catalog remain healthy. Route only to members that passed their latest probe. Publish health lists in configuration order and advance an atomic counter per route. Keep routing tables immutable after publication.

Poll every two seconds for portability across Windows, Linux and container bind mounts. A single writer serializes file changes and probes. Compare bytes to avoid resetting counters on unchanged files. Parse and probe changed configurations before publication. A valid edit resets counters. Reject unreadable or invalid files while continuing to check the live targets.

Probe each distinct origin once per cycle with a one-second deadline, no redirect following and at most 16 concurrent checks. Wait for the cycle to finish before updating pools. Slow targets and large configurations can delay detection. A single failed probe can cause flapping. This trade-off keeps the demonstration predictable.

Global readiness requires coverage of every route. An empty pool returns 503 with Retry-After. Healthy routes still accept traffic. Revisit readiness granularity before deploying behind an external load balancer.
