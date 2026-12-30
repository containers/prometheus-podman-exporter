package exporter

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"

	"github.com/containers/prometheus-podman-exporter/collector"
	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/client_golang/prometheus"
	promcollectors "github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/collectors/version"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var errUnknownCollector = errors.New("unknown or disabled collector")

// handler wraps an unfiltered http.Handler but uses a filtered handler,
// created on the fly, if filtering is requested. Create instances with
// newHandler.
type handler struct {
	unfilteredHandler http.Handler
	// exporterMetricsRegistry is a separate registry for the metrics about
	// the exporter itself.
	exporterMetricsRegistry *prometheus.Registry
	inFlight                chan struct{}
	logger                  *slog.Logger
	podman                  collector.PodmanCollector
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// All scrapes share the same limit, including dynamically filtered handlers.
	if h.inFlight != nil {
		select {
		case h.inFlight <- struct{}{}:
			defer func() { <-h.inFlight }()
		default:
			http.Error(w, "Limit of concurrent requests reached, try again later.", http.StatusServiceUnavailable)

			return
		}
	}

	filters := r.URL.Query()["collect[]"]
	h.logger.Debug("collect query:", "filters", filters)

	if len(filters) == 0 {
		// No filters, use the prepared unfiltered handler.
		h.unfilteredHandler.ServeHTTP(w, r)

		return
	}
	// To serve filtered metrics, we create a filtering handler on the fly.
	filteredHandler, err := h.innerHandler(filters...)
	if err != nil {
		h.logger.Warn("couldn't create filtered metrics handler:", "err", err)
		http.Error(w, err.Error(), http.StatusBadRequest)

		return
	}

	filteredHandler.ServeHTTP(w, r)
}

func newHandler(
	disableExporterMetrics bool,
	maxRequests int,
	logger *slog.Logger,
	instances []pdcs.PodmanInstance,
) http.Handler {
	reg := prometheus.NewRegistry()
	if !disableExporterMetrics {
		pdcs.RegisterHealthMetrics(reg, instances)
	}

	podman, err := collector.NewPodmanCollector(logger, instances)
	if err != nil {
		panic(fmt.Sprintf("Couldn't create collector: %s", err))
	}

	for _, name := range slices.Sorted(maps.Keys(podman.Collectors)) {
		logger.Info("collector", "name", name)
	}

	h := &handler{
		exporterMetricsRegistry: reg,
		logger:                  logger,
		podman:                  *podman,
	}
	if maxRequests > 0 {
		h.inFlight = make(chan struct{}, maxRequests)
	}

	if !disableExporterMetrics {
		h.exporterMetricsRegistry.MustRegister(
			promcollectors.NewProcessCollector(promcollectors.ProcessCollectorOpts{}),
			promcollectors.NewGoCollector(),
		)
	}

	innerHandler, err := h.innerHandler()
	if err != nil {
		panic(fmt.Sprintf("Couldn't create metrics handler: %s", err))
	}

	h.unfilteredHandler = innerHandler

	if !disableExporterMetrics {
		return promhttp.InstrumentMetricHandler(h.exporterMetricsRegistry, h)
	}

	return h
}

func (h *handler) innerHandler(filters ...string) (http.Handler, error) {
	// Copy the collector so each request can select a subset without changing
	// the enabled collectors used by concurrent and subsequent scrapes.
	podc := h.podman
	if len(filters) > 0 {
		podc.Collectors = make(map[string]collector.Collector)
		for _, name := range filters {
			c, ok := h.podman.Collectors[name]
			if !ok {
				return nil, fmt.Errorf("%w %q", errUnknownCollector, name)
			}

			podc.Collectors[name] = c
		}
	}

	r := prometheus.NewRegistry()
	r.MustRegister(version.NewCollector("prometheus_podman_exporter"))

	err := r.Register(podc)
	if err != nil {
		return nil, fmt.Errorf("couldn't register podman collector: %w", err)
	}

	handler := promhttp.HandlerFor(
		prometheus.Gatherers{r, h.exporterMetricsRegistry},
		promhttp.HandlerOpts{
			ErrorLog:      slog.NewLogLogger(h.logger.Handler(), slog.LevelError),
			ErrorHandling: promhttp.ContinueOnError,
			Registry:      h.exporterMetricsRegistry,
		},
	)

	return handler, nil
}
