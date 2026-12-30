package collector

import (
	"log/slog"

	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/client_golang/prometheus"
)

type networkCollector struct {
	info      typedDesc
	logger    *slog.Logger
	instances []pdcs.PodmanInstance
}

func init() {
	registerCollector("network", defaultDisabled, NewNetworkStatsCollector)
}

// NewNetworkStatsCollector returns a Collector exposing network stats information.
func NewNetworkStatsCollector(logger *slog.Logger, instances []pdcs.PodmanInstance) (Collector, error) {
	return &networkCollector{
		info: typedDesc{
			nil,
			prometheus.GaugeValue,
		},
		logger:    logger,
		instances: instances,
	}, nil
}

// Update reads and exposes networks stats.
func (c networkCollector) Update(ch chan<- prometheus.Metric) error {
	return collectInstances(ch, "network", c.instances, func(instance pdcs.PodmanInstance) error {
		reports, err := pdcs.Networks(instance)
		if err != nil {
			return err
		}

		for _, rep := range reports {
			labels := networkDefaultLabels
			labelsValue := []string{rep.Name, rep.ID, rep.Driver, rep.NetworkInterface, rep.Labels}

			// have instance label
			if len(instance.Name) != 0 {
				labels = append(labels, labelInstance)
				labelsValue = append(labelsValue, instance.Name)
			}

			infoDesc := prometheus.NewDesc(
				prometheus.BuildFQName(namespace, "network", "info"),
				"Network information.",
				labels, nil,
			)

			c.info.desc = infoDesc
			ch <- c.info.mustNewConstMetric(1, labelsValue...)
		}

		return nil
	})
}
