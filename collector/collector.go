package collector

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/client_golang/prometheus"
)

const labelCollector = "collector"

const namespace = "podman"

var (
	scrapeDurationDesc = prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "scrape", "collector_duration_seconds"),
		"podman_prometheus_exporter: Duration of a collector scrape.",
		[]string{labelCollector},
		nil,
	)
	instanceSuccessDesc = prometheus.NewDesc(
		"podman_scrape_collector_instance_success",
		"Whether a collector succeeded for a named Podman instance.",
		[]string{labelCollector, labelInstance}, nil,
	)
	scrapeSuccessDesc = prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "scrape", "collector_success"),
		"podman_prometheus_exporter: Whether a collector succeeded.",
		[]string{labelCollector},
		nil,
	)

	// ErrNoData indicates the collector found no data to collect, but had no other error.
	ErrNoData = errors.New("collector returned no data")
)

const (
	defaultEnabled  = true
	defaultDisabled = false
)

var (
	factories      = make(map[string]func(logger *slog.Logger, instances []pdcs.PodmanInstance) (Collector, error))
	collectorState = make(map[string]bool)
)

// Collector is the interface a collector has to implement.
type Collector interface {
	// Get new metrics and expose them via prometheus registry.
	Update(ch chan<- prometheus.Metric) error
}

// Update copies the collector so each concurrent scrape can assign descriptors
// on its own copy of the collector.
type typedDesc struct {
	desc      *prometheus.Desc
	valueType prometheus.ValueType
}

// PodmanCollector implements the prometheus.Collector interface.
type PodmanCollector struct {
	Collectors map[string]Collector
	logger     *slog.Logger
}

// NewPodmanCollector creates a new PodmanCollector.
func NewPodmanCollector(logger *slog.Logger, instances []pdcs.PodmanInstance) (*PodmanCollector, error) {
	collectors := make(map[string]Collector)

	for key, enabled := range collectorState {
		if !enabled {
			continue
		}

		c, err := factories[key](logger, instances)
		if err != nil {
			return nil, err
		}

		collectors[key] = c
	}

	return &PodmanCollector{Collectors: collectors, logger: logger}, nil
}

// Describe implements the prometheus.Collector interface.
func (p PodmanCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- scrapeDurationDesc

	ch <- scrapeSuccessDesc

	ch <- instanceSuccessDesc
}

// Collect implements the prometheus.Collector interface.
func (p PodmanCollector) Collect(ch chan<- prometheus.Metric) {
	wg := sync.WaitGroup{}
	wg.Add(len(p.Collectors))

	for name, c := range p.Collectors {
		go func(name string, c Collector) {
			execute(name, c, ch, p.logger)
			wg.Done()
		}(name, c)
	}

	wg.Wait()
}

func execute(name string, c Collector, ch chan<- prometheus.Metric, logger *slog.Logger) {
	var success float64

	begin := time.Now()
	err := c.Update(ch)
	duration := time.Since(begin)

	if err != nil {
		if IsNoDataError(err) {
			logger.Debug("collector returned no data", "name",
				name,
				"duration_seconds",
				duration.Seconds(),
				"err", err)
		} else {
			logger.Error("collector failed", "name",
				name,
				"duration_seconds",
				duration.Seconds(),
				"err", err)
		}

		success = 0
	} else {
		logger.Debug("collector succeeded", "name",
			name,
			"duration_seconds",
			duration.Seconds())

		success = 1
	}

	ch <- prometheus.MustNewConstMetric(scrapeDurationDesc, prometheus.GaugeValue, duration.Seconds(), name)

	ch <- prometheus.MustNewConstMetric(scrapeSuccessDesc, prometheus.GaugeValue, success, name)
}

// IsNoDataError returns true if error is no data error.
func IsNoDataError(err error) bool {
	return errors.Is(err, ErrNoData)
}

func (d *typedDesc) mustNewConstMetric(value float64, labels ...string) prometheus.Metric {
	return prometheus.MustNewConstMetric(d.desc, d.valueType, value, labels...)
}

func registerCollector(
	collector string,
	enabledByDefault bool,
	factory func(logger *slog.Logger, instances []pdcs.PodmanInstance) (Collector, error),
) {
	collectorState[collector] = enabledByDefault
	factories[collector] = factory
}

// SetPodmanCollectorState enable/disable collectors.
func SetPodmanCollectorState(name string, state bool) {
	for key := range collectorState {
		if key == name {
			collectorState[key] = state
		}
	}
}

func collectInstances(ch chan<- prometheus.Metric, name string, instances []pdcs.PodmanInstance,
	collect func(pdcs.PodmanInstance) error,
) error {
	var failures []error

	for _, instance := range instances {
		connected, err := instance.Connected()
		if err == nil {
			err = collect(connected)
		}

		if instance.Name == "" {
			if err != nil {
				failures = append(failures, err)
			}

			continue
		}

		success := 1.0
		if err != nil {
			success = 0

			failures = append(failures, fmt.Errorf("instance %q: %w", instance.Name, err))
		}

		ch <- prometheus.MustNewConstMetric(instanceSuccessDesc, prometheus.GaugeValue, success, name, instance.Name)
	}

	return errors.Join(failures...)
}
