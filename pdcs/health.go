package pdcs

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	sizeCacheName  = "container_size"
	imageCacheName = "image"
	diskCacheName  = "disk_usage"
)

type healthMetrics struct {
	up            prometheus.Gauge
	lastRefresh   *prometheus.GaugeVec
	refreshErrors *prometheus.CounterVec
	entries       *prometheus.GaugeVec
	duration      *prometheus.HistogramVec
	requestErrors *prometheus.CounterVec
}

// RegisterHealthMetrics attaches per-instance instrumentation before collectors
// and cache workers receive their copies of the instances.
func RegisterHealthMetrics(reg prometheus.Registerer, instances []PodmanInstance) {
	for i := range instances {
		instance := &instances[i]

		target := reg
		if instance.Name != "" {
			target = prometheus.WrapRegistererWith(prometheus.Labels{"podman_instance": instance.Name}, reg)
		}

		instance.health = newHealthMetrics(target)
	}
}

func newHealthMetrics(reg prometheus.Registerer) *healthMetrics {
	cache := []string{"cache"}
	operation := []string{"operation"}
	h := &healthMetrics{
		up: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "podman_instance_up",
			Help: "Whether the most recent completed Podman API request succeeded.",
		}),
		lastRefresh: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "podman_cache_last_refresh_timestamp_seconds",
			Help: "Unix timestamp of the last successful cache refresh, or zero before the first success.",
		}, cache),
		refreshErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "podman_cache_refresh_errors_total",
			Help: "Number of failed cache refreshes.",
		}, cache),
		entries: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "podman_cache_entries",
			Help: "Number of entries currently stored in the cache.",
		}, cache),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "podman_api_request_duration_seconds",
			Help: "Duration of completed Podman API requests in seconds.",
		}, operation),
		requestErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "podman_api_request_errors_total",
			Help: "Number of failed Podman API requests.",
		}, operation),
	}
	reg.MustRegister(h.up, h.lastRefresh, h.refreshErrors, h.entries, h.duration, h.requestErrors)

	return h
}

func (h *healthMetrics) request(operation string, start time.Time, err error) {
	if h == nil {
		return
	}

	h.duration.WithLabelValues(operation).Observe(time.Since(start).Seconds())

	failures := h.requestErrors.WithLabelValues(operation)
	if err != nil {
		failures.Inc()
		h.up.Set(0)

		return
	}

	h.up.Set(1)
}

func (h *healthMetrics) refresh(cache string, entries int, err error) {
	if h == nil {
		return
	}

	h.entries.WithLabelValues(cache).Set(float64(entries))
	last := h.lastRefresh.WithLabelValues(cache)

	failures := h.refreshErrors.WithLabelValues(cache)
	if err != nil {
		failures.Inc()

		return
	}

	last.SetToCurrentTime()
}
