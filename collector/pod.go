package collector

import (
	"log/slog"

	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/client_golang/prometheus"
)

type podCollector struct {
	info            typedDesc
	state           typedDesc
	numOfContainers typedDesc
	created         typedDesc
	logger          *slog.Logger
	instances       []pdcs.PodmanInstance
}

func init() {
	registerCollector("pod", defaultDisabled, NewPodStatsCollector)
}

// NewPodStatsCollector returns a Collector exposing pod stats information.
func NewPodStatsCollector(logger *slog.Logger, instances []pdcs.PodmanInstance) (Collector, error) {
	return &podCollector{
		info: typedDesc{
			nil, prometheus.GaugeValue,
		},
		state: typedDesc{
			nil, prometheus.GaugeValue,
		},
		numOfContainers: typedDesc{
			nil, prometheus.GaugeValue,
		},
		created: typedDesc{
			nil, prometheus.GaugeValue,
		},
		logger:    logger,
		instances: instances,
	}, nil
}

// Update reads and exposes pod stats.
func (c *podCollector) Update(ch chan<- prometheus.Metric) error {
	scrape := *c

	return collectInstances(ch, "pod", c.instances, func(instance pdcs.PodmanInstance) error {
		reports, err := pdcs.Pods(instance)
		if err != nil {
			return err
		}

		for _, rep := range reports {
			scrape.collectPod(ch, instance.Name, rep)
		}

		return nil
	})
}

func (c *podCollector) collectPod(ch chan<- prometheus.Metric, instance string, rep pdcs.Pod) {
	info := c.getPodDescLabels(rep, instance)
	metrics := info

	if !enhanceAllMetrics {
		metrics = metricLabels{
			labels:      podDefaultLabels,
			labelsValue: []string{rep.ID},
		}.withInstance(instance)
	}

	infoDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "pod", "info"),
		"Pod information",
		info.labels, nil,
	)

	stateDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "pod", "state"),
		"Pods current state current state (-1=unknown,0=created,1=error,2=exited,3=paused,4=running,5=degraded,6=stopped).",
		metrics.labels, nil)

	numOfCntDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "pod", "containers"),
		"Number of containers in a pod.",
		metrics.labels, nil,
	)

	createdDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "pod", "created_seconds"),
		"Pods creation time in unixtime.",
		metrics.labels, nil,
	)

	c.info.desc = infoDesc
	c.state.desc = stateDesc
	c.numOfContainers.desc = numOfCntDesc
	c.created.desc = createdDesc

	ch <- c.info.mustNewConstMetric(1, info.labelsValue...)

	ch <- c.state.mustNewConstMetric(float64(rep.State), metrics.labelsValue...)

	ch <- c.numOfContainers.mustNewConstMetric(float64(rep.NumOfContainers), metrics.labelsValue...)

	ch <- c.created.mustNewConstMetric(float64(rep.Created), metrics.labelsValue...)
}

func (c *podCollector) getPodDescLabels(rep pdcs.Pod, instance string) metricLabels {
	podLabels := podDescDefaultLabels
	podLabelsValue := []string{rep.ID, rep.Name, rep.InfraID}

	return metricLabels{labels: podLabels, labelsValue: podLabelsValue}.withExtraLabels(rep.Labels, instance)
}
