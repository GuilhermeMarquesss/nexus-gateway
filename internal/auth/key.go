package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
)

type Credential struct {
	digest  [sha256.Size]byte
	present bool
}

// Extract removes credentials even when a public route is selected.
func Extract(h http.Header) Credential {
	values := h.Values("X-API-Key")
	h.Del("X-API-Key")
	if len(values) != 1 || values[0] == "" {
		return Credential{}
	}
	return Credential{sha256.Sum256([]byte(values[0])), true}
}

func (c Credential) Matches(expected [sha256.Size]byte) bool {
	return c.present && subtle.ConstantTimeCompare(c.digest[:], expected[:]) == 1
}
