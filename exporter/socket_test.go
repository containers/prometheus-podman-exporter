package exporter

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/containers/prometheus-podman-exporter/collector"
	"github.com/containers/prometheus-podman-exporter/pdcs"
)

type testSocket struct {
	*http.Server
	stream chan struct{}
}

func servePodmanSocket(t *testing.T, path string) testSocket {
	t.Helper()
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	stream := make(chan struct{}, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/_ping") {
			w.Header().Set("Libpod-API-Version", "6.1.1")
			_, _ = io.WriteString(w, "OK")
			return
		}
		if strings.HasSuffix(r.URL.Path, "/events") {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			select {
			case stream <- struct{}{}:
			default:
			}
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "[]")
	})}
	t.Cleanup(func() { _ = server.Close() })
	go func() { _ = server.Serve(listener) }()
	return testSocket{server, stream}
}

func TestUnavailableSocketStartup(t *testing.T) {
	collector.SetPodmanCollectorState("network", true)
	t.Cleanup(func() { collector.SetPodmanCollectorState("network", false) })
	for _, mixed := range []bool{false, true} {
		name := "all_offline"
		if mixed {
			name = "mixed"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "late.sock")
			sockets := map[string]string{"late": "unix://" + path}
			if mixed {
				ready := filepath.Join(dir, "up.sock")
				servePodmanSocket(t, ready)
				sockets["up"] = "unix://" + ready
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			instances, err := pdcs.NewRegistry(ctx, sockets, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			log := slog.New(slog.NewTextHandler(io.Discard, nil))
			handler := newHandler(false, 1, log, instances)
			wait := pdcs.StartWorkers(ctx, log, instances, time.Hour, false, false)
			defer func() { cancel(); wait() }()
			scrape := func() string {
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, httptest.NewRequest("GET", "/metrics?collect[]=network", nil))
				if w.Code != http.StatusOK {
					t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
				}
				return w.Body.String()
			}
			check := func(body, instance, value string) {
				t.Helper()
				for _, sample := range []string{
					`podman_instance_up{podman_instance="` + instance + `"} ` + value,
					`podman_scrape_collector_instance_success{collector="network",podman_instance="` + instance + `"} ` + value,
				} {
					if !strings.Contains(body, sample) {
						t.Fatalf("missing %s", sample)
					}
				}
			}
			body := scrape()
			check(body, "late", "0")
			if mixed {
				check(body, "up", "1")
			}
			servePodmanSocket(t, path)
			for !strings.Contains(body, `podman_scrape_collector_success{collector="network"} 1`) {
				select {
				case <-ctx.Done():
					t.Fatal("socket did not recover")
				case <-time.After(50 * time.Millisecond):
					body = scrape()
				}
			}
			check(body, "late", "1")
			if !strings.Contains(body, `podman_cache_entries{cache="container_size",podman_instance="late"} 0`) {
				t.Fatal("missing initial cache refresh after recovery")
			}
		})
	}
}

func TestSocketReconnect(t *testing.T) {
	collector.SetPodmanCollectorState("network", true)
	t.Cleanup(func() { collector.SetPodmanCollectorState("network", false) })
	dir := t.TempDir()
	path := filepath.Join(dir, "restart.sock")
	stable := filepath.Join(dir, "stable.sock")
	server := servePodmanSocket(t, path)
	servePodmanSocket(t, stable)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	instances, err := pdcs.NewRegistry(ctx, map[string]string{"restart": "unix://" + path, "stable": "unix://" + stable}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := newHandler(false, 0, logger, instances)
	wait := pdcs.StartWorkers(ctx, logger, instances, time.Hour, false, false)
	defer func() { cancel(); wait() }()

	scrape := func() string {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/metrics?collect[]=network", nil))
		body := w.Body.String()
		if w.Code != http.StatusOK || !strings.Contains(body, `podman_scrape_collector_instance_success{collector="network",podman_instance="stable"} 1`) {
			t.Fatal("healthy socket stopped serving metrics")
		}
		return body
	}
	const up = `podman_instance_up{podman_instance="restart"} `
	const refresh = `podman_api_request_duration_seconds_count{operation="container_list_size",podman_instance="restart"} `
	if body := scrape(); !strings.Contains(body, up+"1") || !strings.Contains(body, refresh+"1") {
		t.Fatal("initial connection failed")
	}
	for _, count := range []string{"2", "3"} {
		if err := server.Close(); err != nil {
			t.Fatal(err)
		}
		if body := scrape(); !strings.Contains(body, up+"0") {
			t.Fatal("socket loss not detected")
		}
		if body := scrape(); !strings.Contains(body, `podman_scrape_collector_instance_success{collector="network",podman_instance="restart"} 0`) {
			t.Fatal("socket still available during outage")
		}
		server = servePodmanSocket(t, path)
		for {
			select {
			case <-ctx.Done():
				t.Fatal("socket did not reconnect and refresh cache")
			case <-time.After(50 * time.Millisecond):
			}
			body := scrape()
			if strings.Contains(body, up+"1") && strings.Contains(body, refresh+count) && strings.Contains(body, `podman_scrape_collector_success{collector="network"} 1`) {
				break
			}
		}
	}
}

// A cached-only scrape should recover after the stream drops without making
// a live request to trigger the reconnect.
func TestReconnectOnEventStreamLoss(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.sock")
	server := servePodmanSocket(t, path)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	instances, err := pdcs.NewRegistry(ctx, map[string]string{"events": "unix://" + path}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	wait := pdcs.StartWorkers(ctx, logger, instances, time.Hour, true, false)
	defer func() { cancel(); wait() }()
	first, err := instances[0].Connected()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-server.stream:
	case <-ctx.Done():
		t.Fatal("event stream did not start")
	}
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	for {
		_, err := instances[0].Connected()
		if err != nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("stream loss not detected")
		case <-time.After(20 * time.Millisecond):
		}
	}
	server = servePodmanSocket(t, path)
	select {
	case <-server.stream:
	case <-ctx.Done():
		t.Fatal("event stream did not restart")
	}
	for {
		current, err := instances[0].Connected()
		if err == nil {
			if current.ContainerEngine == first.ContainerEngine || current.ImageEngine == first.ImageEngine {
				t.Fatal("old client reused")
			}
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("no new session after stream loss")
		case <-time.After(20 * time.Millisecond):
		}
	}
}
