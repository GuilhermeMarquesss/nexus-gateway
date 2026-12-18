# 0001 — Startup routing and listener isolation

Accepted for Phase 1.

Use a private table built once before binding sockets. Resolve whole path segments from longest to shortest. Reject duplicate prefixes, noncanonical paths and alternate raw encodings. Keep the full path so upstream handlers see the public namespace. The restricted prefix alphabet simplifies comparison.

Accept one origin per route until pool selection is implemented. Reject unknown fields so unsupported protection cannot appear active. An operator must restart to change routes.

Use ReverseProxy with Rewrite to set the destination and a gateway-generated request ID. Context deadlines preserve streaming. Once headers are committed, a later timeout can interrupt the stream but cannot change the status to 504.

Bind probes separately. Readiness means the configuration loaded and the gateway is accepting work. During shutdown mark it unavailable, drain public traffic first and close both listeners within a shared ten-second budget.
