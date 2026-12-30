package collector

import (
	"log/slog"

	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/client_golang/prometheus"
)

type diskUsageCollector struct {
	imagesSize            typedDesc
	imagesReclaimable     typedDesc
	containersSize        typedDesc
	containersReclaimable typedDesc
	volumesSize           typedDesc
	volumesReclaimable    typedDesc
	logger                *slog.Logger
	instances             []pdcs.PodmanInstance
}

func init() {
	registerCollector("disk_usage", defaultDisabled, NewDiskUsageCollector)
}

// NewDiskUsageCollector returns a Collector exposing podman disk usage information.
func NewDiskUsageCollector(logger *slog.Logger, instances []pdcs.PodmanInstance) (Collector, error) {
	return &diskUsageCollector{
		imagesSize:            typedDesc{nil, prometheus.GaugeValue},
		imagesReclaimable:     typedDesc{nil, prometheus.GaugeValue},
		containersSize:        typedDesc{nil, prometheus.GaugeValue},
		containersReclaimable: typedDesc{nil, prometheus.GaugeValue},
		volumesSize:           typedDesc{nil, prometheus.GaugeValue},
		volumesReclaimable:    typedDesc{nil, prometheus.GaugeValue},
		logger:                logger,
		instances:             instances,
	}, nil
}

// Update reads and exposes podman disk usage information.
func (c diskUsageCollector) Update(ch chan<- prometheus.Metric) error {
	return collectInstances(ch, "disk_usage", c.instances, func(instance pdcs.PodmanInstance) error {
		diskUsage, err := pdcs.DiskUsageSummary(instance)
		if err != nil {
			return err
		}

		var labels []string

		var labelsValue []string

		// have instance label
		if len(instance.Name) != 0 {
			labels = []string{labelInstance}
			labelsValue = []string{instance.Name}
		}

		c.imagesSize.desc = newDiskUsageDesc("images_size_bytes",
			"Podman disk usage of images (sum of all image layers).", labels)
		c.imagesReclaimable.desc = newDiskUsageDesc("images_reclaimable_bytes",
			"Podman disk usage estimate of reclaimable image space (images not used by containers).", labels)
		c.containersSize.desc = newDiskUsageDesc("containers_size_bytes",
			"Podman disk usage of containers (sum of container read-write layers).", labels)
		c.containersReclaimable.desc = newDiskUsageDesc("containers_reclaimable_bytes",
			"Podman disk usage estimate of reclaimable container space (containers not running).", labels)
		c.volumesSize.desc = newDiskUsageDesc("volumes_size_bytes",
			"Podman disk usage of local volumes.", labels)
		c.volumesReclaimable.desc = newDiskUsageDesc("volumes_reclaimable_bytes",
			"Podman disk usage estimate of reclaimable local volume space (volumes not used by containers).", labels)

		ch <- c.imagesSize.mustNewConstMetric(float64(diskUsage.ImagesSize), labelsValue...)

		ch <- c.imagesReclaimable.mustNewConstMetric(float64(diskUsage.ImagesReclaimable), labelsValue...)

		ch <- c.containersSize.mustNewConstMetric(float64(diskUsage.ContainersSize), labelsValue...)

		ch <- c.containersReclaimable.mustNewConstMetric(float64(diskUsage.ContainersReclaimable), labelsValue...)

		ch <- c.volumesSize.mustNewConstMetric(float64(diskUsage.VolumesSize), labelsValue...)

		ch <- c.volumesReclaimable.mustNewConstMetric(float64(diskUsage.VolumesReclaimable), labelsValue...)

		return nil
	})
}

func newDiskUsageDesc(name string, help string, labels []string) *prometheus.Desc {
	return prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "disk_usage", name),
		help,
		labels, nil,
	)
}
