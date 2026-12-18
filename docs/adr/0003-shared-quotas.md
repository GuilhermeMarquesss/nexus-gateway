# 0003 — API keys and a shared Redis token bucket

Accepted in Phase 3. Extends the readiness rule from ADR 0002.

A client can switch gateway replicas between requests. Independent in-memory counters would multiply the effective quota. Use one Redis hash per route prefix and API key digest. Each admission is one atomic Lua evaluation on one Redis server. Redis TIME supplies a common clock. Whole milliseconds represent fractional credit, avoiding rounding loss on frequent requests. A full refill period without activity expires the hash.

Each route declares public or api_key access explicitly. Protected routes require a SHA-256 digest and a token bucket. Extract and strip the header before routing, then compare fixed-length digests in constant time against the matched policy. Only one key is accepted per protected route in this version. Use randomly generated high-entropy credentials outside the synthetic demo. Fast hashing cannot protect a guessable password.

A missing, duplicate or invalid credential never reaches the limiter or upstream. A valid credential consumes quota before upstream selection, including when the upstream subsequently fails. Redis evaluation errors deny access with 503. An ambiguous timeout may have consumed a token. Do not automatically replay the command. Readiness checks Redis connectivity when any route needs it. PING alone cannot guarantee permission to execute Lua.

The local demo uses a single ephemeral Redis server. Restarts reset buckets. An operator changing the refill interval changes how existing credit is interpreted. Coordinate policy changes across replicas. Production deployment would require network isolation, authenticated encrypted connections, key rotation, persistence and a tested Redis availability strategy.
