package collector

import (
	"log/slog"

	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/client_golang/prometheus"
)

type imageCollector struct {
	info      typedDesc
	size      typedDesc
	created   typedDesc
	logger    *slog.Logger
	instances []pdcs.PodmanInstance
}

func init() {
	registerCollector("image", defaultDisabled, NewImageStatsCollector)
}

// NewImageStatsCollector returns a Collector exposing image stats information.
func NewImageStatsCollector(logger *slog.Logger, instances []pdcs.PodmanInstance) (Collector, error) {
	return &imageCollector{
		info: typedDesc{
			nil, prometheus.GaugeValue,
		},
		size: typedDesc{
			nil, prometheus.GaugeValue,
		},
		created: typedDesc{
			nil, prometheus.GaugeValue,
		},
		logger:    logger,
		instances: instances,
	}, nil
}

// Update reads and exposes images stats.
func (c *imageCollector) Update(ch chan<- prometheus.Metric) error {
	scrape := *c

	return collectInstances(ch, "image", c.instances, func(instance pdcs.PodmanInstance) error {
		reports, err := pdcs.Images(instance)
		if err != nil {
			return err
		}

		for _, rep := range reports {
			scrape.collectImage(ch, instance.Name, rep)
		}

		return nil
	})
}

func (c *imageCollector) collectImage(ch chan<- prometheus.Metric, instance string, rep pdcs.Image) {
	info := c.getImageDescLabels(rep, instance)
	metrics := info

	if !enhanceAllMetrics {
		metrics = metricLabels{
			labels:      imageDefaultLabels,
			labelsValue: []string{rep.ID, rep.Repository, rep.Tag},
		}.withInstance(instance)
	}

	infoDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "image", "info"),
		"Image information.",
		info.labels, nil,
	)

	sizeDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "image", "size"),
		"Image size.",
		metrics.labels, nil,
	)

	createdDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "image", "created_seconds"),
		"Image creation time in unixtime.",
		metrics.labels, nil,
	)

	c.info.desc = infoDesc
	c.created.desc = createdDesc
	c.size.desc = sizeDesc

	ch <- c.info.mustNewConstMetric(1, info.labelsValue...)

	ch <- c.size.mustNewConstMetric(float64(rep.Size), metrics.labelsValue...)

	ch <- c.created.mustNewConstMetric(float64(rep.Created), metrics.labelsValue...)
}

func (c *imageCollector) getImageDescLabels(rep pdcs.Image, instance string) metricLabels {
	imageLabels := imageDescDefaultLabels
	imageLabelsValue := []string{rep.ID, rep.ParentID, rep.Repository, rep.Tag, rep.Digest}

	return metricLabels{labels: imageLabels, labelsValue: imageLabelsValue}.withExtraLabels(rep.Labels, instance)
}
