package config

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	route := "- {auth: public, prefix: /api/a, upstreams: ['http://localhost:80'], timeout: 1s}\n"
	load := func(s string) error { _, err := Load(strings.NewReader("routes:\n" + s)); return err }
	if err := load(route); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"", route + route, route + "---\n{}", route + "auth: true", strings.Replace(route, "http", "ftp", 1), strings.Replace(route, "80", "65536", 1), strings.Replace(route, "1s", "0s", 1), strings.Replace(route, "localhost", "user@localhost", 1), strings.Replace(route, "/api/a", "/api/..", 1)} {
		if load(s) == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestPolicyValidation(t *testing.T) {
	hash := "754e983b1aa7c8df71729598b1b2b7f24ce8413fccc043e43277453d7e94d2c7"
	for _, policy := range []string{"", "auth: unknown,", "auth: public, key_sha256: invalid,", "auth: api_key,", "auth: api_key, key_sha256: " + hash + ",", "auth: api_key, key_sha256: " + hash + ", rate_limit: {capacity: 0, interval: 1s},", "auth: api_key, key_sha256: " + hash + ", rate_limit: {capacity: 2, interval: 1ns},"} {
		doc := "routes:\n- {" + policy + " prefix: /api/a, upstreams: ['http://localhost'], timeout: 2s}"
		if _, err := Load(strings.NewReader(doc)); err == nil {
			t.Errorf("accepted %s", policy)
		}
	}
}
