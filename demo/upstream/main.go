package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"time"
)

func main() {
	name := flag.String("name", "orders", "synthetic service")
	addr := flag.String("listen", "127.0.0.1:9001", "listen address")
	flag.Parse()
	s := http.Server{Addr: *addr, ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"traceparent": r.Header.Get("Traceparent"), "service": *name, "path": r.URL.Path, "request_id": r.Header.Get("X-Request-ID")})
	})}
	log.Fatal(s.ListenAndServe())
}
