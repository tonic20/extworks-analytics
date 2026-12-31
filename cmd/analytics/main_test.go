package main

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/tonic20/extworks-analytics/internal/ingest"
)

func TestInvalidConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	for _, args := range [][]string{nil, {"invalid"}, {"serve"}, {"migrate"}} {
		if err := run(args); err == nil {
			t.Fatalf("expected invalid configuration for %v", args)
		}
	}
	t.Setenv("DATABASE_URL", "://invalid")
	if err := run([]string{"serve"}); err == nil {
		t.Fatal("expected invalid database configuration")
	}
}

func TestServeShutdown(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, listener, ingest.Handler(ingest.Store{})) }()
	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Get("http://" + listener.Addr().String() + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatal(response.Status)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop")
	}
}
