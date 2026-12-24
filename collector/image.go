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

type imageDescLabels struct {
	labels      []string
	labelsValue []string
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
	imgLabels := imageDefaultLabels

	for _, instance := range c.instances {
		reports, err := pdcs.Images(instance)
		if err != nil {
			return err
		}

		for _, rep := range reports {
			imageLabelsInfo := c.getImageDescLabels(rep, instance.Name)

			if enhanceAllMetrics {
				imgLabels = imageLabelsInfo.labels
			}

			infoDesc := prometheus.NewDesc(
				prometheus.BuildFQName(namespace, "image", "info"),
				"Image information.",
				imageLabelsInfo.labels, nil,
			)

			sizeDesc := prometheus.NewDesc(
				prometheus.BuildFQName(namespace, "image", "size"),
				"Image size.",
				imgLabels, nil,
			)

			createdDesc := prometheus.NewDesc(
				prometheus.BuildFQName(namespace, "image", "created_seconds"),
				"Image creation time in unixtime.",
				imgLabels, nil,
			)

			c.info.desc = infoDesc
			c.created.desc = createdDesc
			c.size.desc = sizeDesc

			ch <- c.info.mustNewConstMetric(1, imageLabelsInfo.labelsValue...)

			if enhanceAllMetrics {
				ch <- c.size.mustNewConstMetric(float64(rep.Size), imageLabelsInfo.labelsValue...)

				ch <- c.created.mustNewConstMetric(float64(rep.Created), imageLabelsInfo.labelsValue...)

				continue
			}

			ch <- c.size.mustNewConstMetric(float64(rep.Size), rep.ID, rep.Repository, rep.Tag)

			ch <- c.created.mustNewConstMetric(float64(rep.Created), rep.ID, rep.Repository, rep.Tag)
		}
	}

	return nil
}

func (c *imageCollector) getImageDescLabels(rep pdcs.Image, instance string) *imageDescLabels {
	imageLabels := imageDescDefaultLabels
	imageLabelsValue := []string{rep.ID, rep.ParentID, rep.Repository, rep.Tag, rep.Digest} //nolint:prealloc

	extraLabels, extraValues := c.getExtraLabelsAndValues(imageLabels, rep)

	imageLabels = append(imageLabels, extraLabels...)
	imageLabelsValue = append(imageLabelsValue, extraValues...)

	// have instance label
	if len(instance) != 0 {
		imageLabels = append(imageLabels, labelInstance)
		imageLabelsValue = append(imageLabelsValue, instance)
	}

	imgDescLabels := imageDescLabels{
		labels:      imageLabels,
		labelsValue: imageLabelsValue,
	}

	return &imgDescLabels
}

func (c *imageCollector) getExtraLabelsAndValues(collectorLabels []string, rep pdcs.Image) ([]string, []string) {
	extraLabels := make([]string, 0)
	extraValues := make([]string, 0)

	for label, value := range rep.Labels {
		if slicesContains(collectorLabels, label) {
			continue
		}

		validLabel := sanitizeLabelName(label)
		if storeLabels {
			extraLabels = append(extraLabels, validLabel)
			extraValues = append(extraValues, value)
		} else if whitelistContains(label) {
			extraLabels = append(extraLabels, validLabel)
			extraValues = append(extraValues, value)
		}
	}

	return extraLabels, extraValues
}
