package pdcs

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"go.podman.io/podman/v6/libpod/events"
	"go.podman.io/podman/v6/pkg/domain/entities"
)

type eventEngine struct {
	sizeTestEngine
	opened chan chan events.ReadResult
}

func (e eventEngine) Events(_ context.Context, opts entities.EventsOptions) error {
	e.opened <- opts.EventChan
	return nil
}

type listEngine struct {
	entities.ImageEngine
	calls chan struct{}
}

func (e listEngine) List(context.Context, entities.ImageListOptions) ([]*entities.ImageSummary, error) {
	e.calls <- struct{}{}
	return nil, nil
}

func TestWorkerIsolationAndShutdown(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	instances := make([]PodmanInstance, 2)
	for i, name := range []string{"one", "two"} {
		instances[i] = PodmanInstance{Name: name, cache: &instanceCache{}, ContainerEngine: eventEngine{opened: make(chan chan events.ReadResult, 1)}, ImageEngine: listEngine{calls: make(chan struct{}, 4)}}
	}
	wait := StartWorkers(ctx, slog.Default(), instances, time.Hour, true, false)
	defer func() { cancel(); wait() }()
	var streams []chan events.ReadResult
	for _, i := range instances {
		select {
		case stream := <-i.ContainerEngine.(eventEngine).opened:
			streams = append(streams, stream)
		case <-ctx.Done():
			t.Fatal("missing event stream")
		}
		<-i.ImageEngine.(listEngine).calls
	}
	streams[1] <- events.ReadResult{Event: &events.Event{Type: events.Image}}
	select {
	case <-instances[1].ImageEngine.(listEngine).calls:
	case <-ctx.Done():
		t.Fatal("image cache not refreshed")
	}
	if len(instances[0].ImageEngine.(listEngine).calls) != 0 {
		t.Fatal("unrelated instance refreshed")
	}
	cancel()
	done := make(chan struct{})
	go func() { wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("workers did not stop")
	}
}

func TestSocketConfiguration(t *testing.T) {
	for _, sockets := range []map[string]string{{"": "unix:///run/test.sock"}, {"bad": "unsupported://example"}, {"bad": "tcp://"}, {"bad": "unix://"}} {
		if _, err := NewRegistry(t.Context(), sockets, time.Second); err == nil {
			t.Fatalf("accepted invalid configuration %v", sockets)
		}
	}
}

func TestPendingSocketShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	instances := []PodmanInstance{{Name: "offline", pending: &pendingSocket{uri: "unix:///not-running.sock", initialErr: errSocketUnavailable}}}
	wait := StartWorkers(ctx, slog.Default(), instances, time.Hour, true, true)
	cancel()
	done := make(chan struct{})
	go func() { wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("pending socket retry did not stop")
	}
}

func TestSSHConnectionDeferred(t *testing.T) {
	instances, err := NewRegistry(t.Context(), map[string]string{"remote": "ssh://example.invalid/run/podman.sock"}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if instances[0].pending == nil || instances[0].pending.initialErr != nil {
		t.Fatal("unexpected SSH dial during registry initialization")
	}
}
