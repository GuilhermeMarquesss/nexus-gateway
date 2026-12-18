package proxy

import (
	"errors"
	"net/http"
	"net/http/httputil"
	"strings"

	"nexus.local/gateway/internal/telemetry"
)

// ReverseProxy handles standard hop-by-hop and Connection-nominated fields.
// Discard nonstandard forwarding hints and disable protocol upgrades.
func strip(h http.Header) {
	for name := range h {
		switch strings.ToLower(name) {
		case "forwarded", "x-real-ip", "x-api-key", "connection", "upgrade", "te", "trailer":
			delete(h, name)
		default:
			if strings.HasPrefix(strings.ToLower(name), "x-forwarded-") {
				delete(h, name)
			}
		}
	}
}

func rewrite(p *httputil.ProxyRequest) {
	strip(p.Out.Header)
	p.Out.Trailer = nil
	p.SetXForwarded()
	telemetry.Inject(p.Out)
	// The public Host header is client controlled.
	p.Out.Header.Del("X-Forwarded-Host")
	p.Out.Header.Set(requestID, p.In.Header.Get(requestID))
}

func cleanResponse(res *http.Response) error {
	if res.StatusCode == http.StatusSwitchingProtocols {
		return errors.New("upgrades unsupported")
	}
	strip(res.Header)
	res.Header.Del(requestID)
	return nil
}
