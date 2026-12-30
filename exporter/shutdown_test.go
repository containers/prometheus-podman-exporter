package exporter

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

func TestServeShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		time.Sleep(10 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	})}
	done := make(chan error, 1)
	go func() { done <- serve(ctx, server, func() error { return server.Serve(listener) }) }()
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Get("http://" + listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("got %d", response.StatusCode)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down")
	}
}

func TestCommandContext(t *testing.T) {
	cmd := &cobra.Command{}
	if commandContext(cmd) == nil {
		t.Fatal("direct Start needs a non-nil context")
	}
	cmd.SetContext(t.Context())
	if commandContext(cmd) != t.Context() {
		t.Fatal("caller context was replaced")
	}
}
