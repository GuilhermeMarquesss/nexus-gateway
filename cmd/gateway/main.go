package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"nexus.local/gateway/internal/proxy"
	"nexus.local/gateway/internal/ratelimit"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	file := flag.String("config", "configs/gateway.yaml", "route file")
	public := flag.String("listen", "127.0.0.1:8080", "proxy address")
	admin := flag.String("admin", "127.0.0.1:8081", "probe address")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *file, *public, *admin); err != nil {
		slog.Error("gateway stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, file, public, admin string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	limiter := ratelimit.New(addr, os.Getenv("REDIS_PASSWORD"))
	defer limiter.Close()
	gateway, err := proxy.Open(ctx, file, limiter)
	if err != nil {
		return err
	}
	p, err := net.Listen("tcp", public)
	if err != nil {
		return err
	}
	defer p.Close()
	a, err := net.Listen("tcp", admin)
	if err != nil {
		return err
	}
	defer a.Close()
	go gateway.Watch(ctx, file)
	return serve(ctx, p, a, gateway)
}

func serve(ctx context.Context, p, a net.Listener, h http.Handler) error {
	var draining atomic.Bool
	mux := http.NewServeMux()
	if g, ok := h.(interface{ Metrics() http.Handler }); ok {
		mux.Handle("GET /metrics", g.Metrics())
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "ok") })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if draining.Load() {
			http.Error(w, "draining", 503)
			return
		}
		if g, ok := h.(interface{ Ready() bool }); ok && !g.Ready() {
			http.Error(w, "required dependency unavailable", 503)
			return
		}
		fmt.Fprintln(w, "ready")
	})
	server := func(handler http.Handler) *http.Server {
		return &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	}
	public, admin := server(h), server(mux)
	errs := make(chan error, 2)
	go func() { errs <- public.Serve(p) }()
	go func() { errs <- admin.Serve(a) }()
	slog.Info("listening", "public", p.Addr().String(), "admin", a.Addr().String())
	var err error
	select {
	case <-ctx.Done():
	case err = <-errs:
	}
	draining.Store(true)
	slog.Info("draining")
	deadline, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, s := range []*http.Server{public, admin} {
		if e := s.Shutdown(deadline); e != nil {
			err = errors.Join(err, e, s.Close())
		}
	}
	return err
}
