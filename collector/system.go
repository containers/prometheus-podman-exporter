package collector

import (
	"log/slog"

	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/client_golang/prometheus"
)

type systemCollector struct {
	podmanVer  typedDesc
	runtimeVer typedDesc
	conmonVer  typedDesc
	buildahVer typedDesc
	logger     *slog.Logger
	instances  []pdcs.PodmanInstance
}

func init() {
	registerCollector("system", defaultDisabled, NewSystemCollector)
}

// NewSystemCollector returns a Collector exposing podman system information.
func NewSystemCollector(logger *slog.Logger, instances []pdcs.PodmanInstance) (Collector, error) {
	return &systemCollector{
		podmanVer: typedDesc{
			nil, prometheus.GaugeValue,
		},
		runtimeVer: typedDesc{
			nil, prometheus.GaugeValue,
		},
		conmonVer: typedDesc{
			nil, prometheus.GaugeValue,
		},
		buildahVer: typedDesc{
			nil, prometheus.GaugeValue,
		},
		logger:    logger,
		instances: instances,
	}, nil
}

// Update reads and exposes system information.
func (c systemCollector) Update(ch chan<- prometheus.Metric) error {
	return collectInstances(ch, "system", c.instances, func(instance pdcs.PodmanInstance) error {
		info, err := pdcs.SystemInfo(instance)
		if err != nil {
			return err
		}

		labels := make([]string, 0, len(systemDefaultLabels)+1)

		var labelsValue []string

		// have instance label
		if len(instance.Name) != 0 {
			labels = []string{labelInstance}
			labelsValue = []string{instance.Name}
		}

		labels = append(labels, systemDefaultLabels...)

		c.podmanVer.desc = prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "system", "api_version"),
			"Podman system api version.",
			labels, nil,
		)
		c.runtimeVer.desc = prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "system", "runtime_version"),
			"Podman system runtime version.",
			labels, nil,
		)
		c.conmonVer.desc = prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "system", "conmon_version"),
			"Podman system conmon version.",
			labels, nil,
		)
		c.buildahVer.desc = prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "system", "buildah_version"),
			"Podman system buildahVer version.",
			labels, nil,
		)

		ch <- c.podmanVer.mustNewConstMetric(1, append(labelsValue, info.Podman)...)

		ch <- c.runtimeVer.mustNewConstMetric(1, append(labelsValue, info.Runtime)...)

		ch <- c.conmonVer.mustNewConstMetric(1, append(labelsValue, info.Conmon)...)

		ch <- c.buildahVer.mustNewConstMetric(1, append(labelsValue, info.Buildah)...)

		return nil
	})
}
