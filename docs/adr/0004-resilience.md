# 0004 — Circuit breakers, retry budget and header boundaries

Accepted in Phase 4.

Active probes can succeed while application calls fail. Each gateway keeps one circuit per configured origin, shared by routes and retained across reloads for unchanged origins. Probe results still determine the healthy pool and readiness. A ready gateway can therefore return 503 while every eligible circuit is open.

Three consecutive transport failures or 5xx responses open the circuit for ten seconds. A mutex protects transitions and a generation counter ignores stale completions. Only one caller can enter half-open. Cancellation by the client releases the trial without counting a failure. A route deadline counts as a failure. Measurement ends at response headers, so mid-stream errors cannot trigger retries.

Run the retry policy inside the reverse proxy transport, after authentication and quota admission. Allow at most two application-level attempts across distinct eligible origins for GET and HEAD without a body. Preserve the original deadline and request ID. Retry transport failures except cancellation and deadline expiry, or status 502, 503 and 504 without Retry-After. Return the last result if no alternate origin is eligible. Never buffer uploads or replay a request body. Go's underlying HTTP transport retains its own connection management behavior.

Use ReverseProxy for standard hop-by-hop removal. Rebuild forwarding metadata from the immediate peer and scheme. Discard client-supplied host hints. Suppress informational responses, upgrades and trailers. Detach response metadata before streaming because the Go transport can populate trailers at EOF. The demo assumes a directly connected client. Deployments behind another proxy would need an explicit trusted-proxy policy.
