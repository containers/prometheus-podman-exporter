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

func servePodmanSocket(t *testing.T, path string) {
	t.Helper()
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/_ping") {
			w.Header().Set("Libpod-API-Version", "6.1.1")
			_, _ = io.WriteString(w, "OK")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "[]")
	})}
	t.Cleanup(func() { _ = server.Close() })
	go func() { _ = server.Serve(listener) }()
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
