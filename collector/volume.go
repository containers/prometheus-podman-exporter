package collector

import (
	"log/slog"

	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/client_golang/prometheus"
)

type volumeCollector struct {
	info      typedDesc
	created   typedDesc
	logger    *slog.Logger
	instances []pdcs.PodmanInstance
}

func init() {
	registerCollector("volume", defaultDisabled, NewVolumeStatsCollector)
}

// NewVolumeStatsCollector returns a Collector exposing volume stats information.
func NewVolumeStatsCollector(logger *slog.Logger, instances []pdcs.PodmanInstance) (Collector, error) {
	return &volumeCollector{
		info: typedDesc{
			nil, prometheus.GaugeValue,
		},
		created: typedDesc{
			nil, prometheus.GaugeValue,
		},
		logger:    logger,
		instances: instances,
	}, nil
}

// Update reads and exposes networks stats.
func (c volumeCollector) Update(ch chan<- prometheus.Metric) error {
	return collectInstances(ch, "volume", c.instances, func(instance pdcs.PodmanInstance) error {
		var createdLabels []string

		volumeLabels := make([]string, 0, len(volumeDefaultLabels)+1)

		var labelsValue []string

		// have instance label
		if len(instance.Name) != 0 {
			createdLabels = []string{labelInstance}
			volumeLabels = []string{labelInstance}
			labelsValue = []string{instance.Name}
		}

		volumeLabels = append(volumeLabels, volumeDefaultLabels...)

		if enhanceAllMetrics {
			createdLabels = append(createdLabels, volumeDefaultLabels...)
		} else {
			createdLabels = append(createdLabels, labelName)
		}

		c.info.desc = prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "volume", "info"),
			"Volume information.",
			volumeLabels, nil,
		)
		c.created.desc = prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "volume", "created_seconds"),
			"Volume creation time in unixtime.",
			createdLabels, nil,
		)

		reports, err := pdcs.Volumes(instance)
		if err != nil {
			return err
		}

		for _, rep := range reports {
			ch <- c.info.mustNewConstMetric(1, append(labelsValue, rep.Name, rep.Driver, rep.MountPoint)...)

			if enhanceAllMetrics {
				ch <- c.created.mustNewConstMetric(
					float64(rep.Created),
					append(labelsValue, rep.Name, rep.Driver, rep.MountPoint)...,
				)

				continue
			}

			ch <- c.created.mustNewConstMetric(float64(rep.Created), append(labelsValue, rep.Name)...)
		}

		return nil
	})
}
