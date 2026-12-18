package proxy

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"nexus.local/gateway/internal/config"
	"nexus.local/gateway/internal/telemetry"
)

type snapshot struct {
	origins       map[string]*origin
	requiresRedis bool
	handler       http.Handler
	pools         map[string]*pool
}

// The watcher is the only writer. Each request retains one complete snapshot.
type Gateway struct {
	metrics *telemetry.Recorder
	limiter Limiter
	current atomic.Pointer[snapshot]
	source  []byte
}

func Open(ctx context.Context, path string, limiter Limiter) (*Gateway, error) {
	g := &Gateway{limiter: limiter, metrics: telemetry.New()}
	if err := g.refresh(ctx, path); err != nil {
		return nil, err
	}
	return g, nil
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.current.Load().handler.ServeHTTP(w, r)
}

func (g *Gateway) Ready() bool {
	s := g.current.Load()
	for _, p := range s.pools {
		if len(*p.healthy.Load()) == 0 {
			return false
		}
	}
	return !s.requiresRedis || (g.limiter != nil && g.limiter.Ready())
}

func (g *Gateway) refresh(ctx context.Context, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if g.current.Load() != nil && bytes.Equal(data, g.source) {
		g.current.Load().check(ctx)
		return ctx.Err()
	}
	routes, err := config.Load(bytes.NewReader(data))
	if err != nil {
		return err
	}
	s := build(routes, g.limiter, g.current.Load(), g.metrics)
	s.check(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	g.source = data
	g.current.Store(s)
	slog.Info("configuration activated", "routes", len(routes))
	return nil
}

func (g *Gateway) Watch(ctx context.Context, path string) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := g.refresh(ctx, path); err != nil && ctx.Err() == nil {
				slog.Warn("reload rejected, keeping previous routes", "error", err)
				g.current.Load().check(ctx)
			}
		}
	}
}

func (g *Gateway) Metrics() http.Handler { return g.metrics.Handler() }
