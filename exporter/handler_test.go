package exporter

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/containers/prometheus-podman-exporter/collector"
)

func TestCollectorFilters(t *testing.T) {
	collector.SetPodmanCollectorState("image", true)
	t.Cleanup(func() { collector.SetPodmanCollectorState("image", false) })
	h := newHandler(true, 1, slog.Default(), nil)

	for _, tc := range []struct {
		query            string
		status           int
		container, image bool
	}{
		{"?collect[]=image", 200, false, true},
		{"?collect[]=container&collect[]=container", 200, true, false},
		{"?collect[]=container&collect[]=image", 200, true, true},
		{"?collect[]=unknown", 400, false, false},
		{"?collect[]=container&collect[]=pod", 400, false, false},
		{"?collect[]=", 400, false, false},
		{"", 200, true, true},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics"+tc.query, nil))
		body := w.Body.String()
		if w.Code != tc.status ||
			strings.Contains(body, `podman_scrape_collector_success{collector="container"} 1`) != tc.container ||
			strings.Contains(body, `podman_scrape_collector_success{collector="image"} 1`) != tc.image {
			t.Errorf("query %q: got HTTP %d and body %s", tc.query, w.Code, body)
		}
	}
}

type overlappingWriter struct {
	http.ResponseWriter
	once   sync.Once
	scrape func()
}

func (w *overlappingWriter) Write(p []byte) (int, error) {
	w.once.Do(w.scrape)
	return w.ResponseWriter.Write(p)
}

func TestSharedScrapeLimit(t *testing.T) {
	paths := []string{"/metrics", "/metrics?collect[]=container"}
	for _, limit := range []int{0, 1} {
		h := newHandler(false, limit, slog.Default(), nil)
		for _, path := range paths {
			outer := httptest.NewRecorder()
			w := &overlappingWriter{ResponseWriter: outer, scrape: func() {
				for _, nested := range paths {
					inner := httptest.NewRecorder()
					h.ServeHTTP(inner, httptest.NewRequest(http.MethodGet, nested, nil))
					want := http.StatusOK
					if limit == 1 {
						want = http.StatusServiceUnavailable
					}
					if inner.Code != want {
						t.Errorf("limit %d, %s during %s: got %d, want %d", limit, nested, path, inner.Code, want)
					}
				}
			}}
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			if outer.Code != http.StatusOK || outer.Body.Len() == 0 {
				t.Fatalf("outer scrape %s failed: HTTP %d", path, outer.Code)
			}
		}
	}
}
