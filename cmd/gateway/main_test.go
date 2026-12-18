package main

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestDrain(t *testing.T) {
	listen := func() net.Listener {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	p, a := listen(), listen()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	release := make(chan struct{})
	started := make(chan struct{})
	go func() {
		done <- serve(ctx, p, a, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-release
			w.WriteHeader(204)
		}))
	}()
	client := http.Client{Timeout: 3 * time.Second}
	get := func(l net.Listener, path string) int {
		res, err := client.Get("http://" + l.Addr().String() + path)
		if err != nil {
			return 0
		}
		res.Body.Close()
		return res.StatusCode
	}
	if get(a, "/healthz") != 200 || get(a, "/readyz") != 200 || get(a, "/api/a") != 404 {
		t.Fatal("admin probes")
	}
	result := make(chan int, 1)
	go func() { result <- get(p, "/") }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request stalled")
	}
	cancel()
	deadline := time.Now().Add(2 * time.Second)
	for get(a, "/readyz") != 503 {
		if time.Now().After(deadline) {
			close(release)
			t.Fatal("still ready")
		}
		time.Sleep(time.Millisecond)
	}
	close(release)
	if <-result != 204 {
		t.Fatal("in-flight request lost")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
