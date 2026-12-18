package routing

import (
	"net/http"
	"path"
	"strings"
)

// Match the longest complete segment prefix regardless of declaration order.
type Table map[string]http.Handler

func (t Table) Match(p string) http.Handler {
	if strings.ContainsAny(p, "\\\x00") || (path.Clean(p) != p && path.Clean(p)+"/" != p) {
		return nil
	}
	for {
		if h := t[p]; h != nil {
			return h
		}
		i := strings.LastIndexByte(p, '/')
		if i <= 0 {
			return nil
		}
		p = p[:i]
	}
}
