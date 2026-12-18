package config

import (
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"go.yaml.in/yaml/v3"
)

type Limit struct {
	Capacity int
	Interval time.Duration
}

type Policy struct {
	Digest [32]byte
	Limit  Limit
}

type Route struct {
	Policy  *Policy
	Prefix  string
	Targets []url.URL
	Timeout time.Duration
}

var prefix = regexp.MustCompile("^/api(/[A-Za-z0-9_-]+)*$")

func Load(r io.Reader) ([]Route, error) {
	var doc struct {
		Routes []struct {
			Auth      string
			KeyHash   string `yaml:"key_sha256"`
			RateLimit *Limit `yaml:"rate_limit"`
			Prefix    string
			Upstreams []string
			Timeout   time.Duration
		}
	}
	d := yaml.NewDecoder(r)
	d.KnownFields(true)
	if err := d.Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	if d.Decode(new(any)) != io.EOF || len(doc.Routes) == 0 {
		return nil, fmt.Errorf("expected one document with routes")
	}
	seen := map[string]bool{}
	var routes []Route
	for i, v := range doc.Routes {
		if !prefix.MatchString(v.Prefix) || seen[v.Prefix] || v.Timeout <= 0 || len(v.Upstreams) == 0 {
			return nil, fmt.Errorf("route %d requires a unique /api prefix, positive timeout and at least one upstream", i+1)
		}
		seen[v.Prefix] = true
		var targets []url.URL
		origins := map[string]bool{}
		for _, raw := range v.Upstreams {
			if origins[raw] {
				return nil, fmt.Errorf("route %d repeats an upstream", i+1)
			}
			origins[raw] = true
			u, err := url.Parse(raw)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || raw != u.Scheme+"://"+u.Host {
				return nil, fmt.Errorf("route %d requires an HTTP(S) origin", i+1)
			}
			if u.Port() != "" || u.Host[len(u.Host)-1] == ':' {
				p, err := strconv.Atoi(u.Port())
				if err != nil || p < 1 || p > 65535 {
					return nil, fmt.Errorf("route %d has invalid port", i+1)
				}
			}
			targets = append(targets, *u)
		}
		route := Route{Prefix: v.Prefix, Targets: targets, Timeout: v.Timeout}
		switch v.Auth {
		case "public":
			if v.KeyHash != "" || v.RateLimit != nil {
				return nil, fmt.Errorf("route %d: unexpected public policy", i+1)
			}
		case "api_key":
			digest, err := hex.DecodeString(v.KeyHash)
			limit := v.RateLimit
			if err != nil || len(digest) != 32 || limit == nil || limit.Capacity < 1 || limit.Capacity > 1000000 || limit.Interval < time.Millisecond || limit.Interval > 24*time.Hour || limit.Interval%time.Millisecond != 0 {
				return nil, fmt.Errorf("route %d: invalid key digest or rate limit", i+1)
			}
			route.Policy = &Policy{Digest: [32]byte(digest), Limit: *limit}
		default:
			return nil, fmt.Errorf("route %d: explicit public or api_key auth required", i+1)
		}
		routes = append(routes, route)
	}
	return routes, nil
}
