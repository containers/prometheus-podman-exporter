package collector

import (
	"log/slog"

	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/client_golang/prometheus"
)

type containerCollector struct {
	info             typedDesc
	state            typedDesc
	health           typedDesc
	created          typedDesc
	started          typedDesc
	exited           typedDesc
	exitCode         typedDesc
	pids             typedDesc
	cpu              typedDesc
	cpuSystem        typedDesc
	memUsage         typedDesc
	memLimit         typedDesc
	netInput         typedDesc
	netInputDropped  typedDesc
	netInputErrors   typedDesc
	netInputPackets  typedDesc
	netOutput        typedDesc
	netOutputDropped typedDesc
	netOutputErrors  typedDesc
	netOutputPackets typedDesc
	blockInput       typedDesc
	blockOutput      typedDesc
	rwSize           typedDesc
	rootFsSize       typedDesc
	logger           *slog.Logger
	instances        []pdcs.PodmanInstance
}

func init() {
	registerCollector("container", defaultEnabled, NewContainerStatsCollector)
}

// NewContainerStatsCollector returns a Collector exposing containers stats information.
func NewContainerStatsCollector(logger *slog.Logger, instances []pdcs.PodmanInstance) (Collector, error) {
	return &containerCollector{
		info: typedDesc{
			nil, prometheus.GaugeValue,
		},
		state: typedDesc{
			nil, prometheus.GaugeValue,
		},
		health: typedDesc{
			nil, prometheus.GaugeValue,
		},
		created: typedDesc{
			nil, prometheus.GaugeValue,
		},
		started: typedDesc{
			nil, prometheus.GaugeValue,
		},
		exited: typedDesc{
			nil, prometheus.GaugeValue,
		},
		exitCode: typedDesc{
			nil, prometheus.GaugeValue,
		},
		pids: typedDesc{
			nil, prometheus.GaugeValue,
		},
		cpu: typedDesc{
			nil, prometheus.CounterValue,
		},
		cpuSystem: typedDesc{
			nil, prometheus.CounterValue,
		},
		memUsage: typedDesc{
			nil, prometheus.GaugeValue,
		},
		memLimit: typedDesc{
			nil, prometheus.GaugeValue,
		},
		netInput: typedDesc{
			nil, prometheus.CounterValue,
		},
		netInputDropped: typedDesc{
			nil, prometheus.CounterValue,
		},
		netInputErrors: typedDesc{
			nil, prometheus.CounterValue,
		},
		netInputPackets: typedDesc{
			nil, prometheus.CounterValue,
		},
		netOutput: typedDesc{
			nil, prometheus.CounterValue,
		},
		netOutputDropped: typedDesc{
			nil, prometheus.CounterValue,
		},
		netOutputErrors: typedDesc{
			nil, prometheus.CounterValue,
		},
		netOutputPackets: typedDesc{
			nil, prometheus.CounterValue,
		},
		blockInput: typedDesc{
			nil, prometheus.CounterValue,
		},
		blockOutput: typedDesc{
			nil, prometheus.CounterValue,
		},
		rwSize: typedDesc{
			nil, prometheus.GaugeValue,
		},
		rootFsSize: typedDesc{
			nil, prometheus.GaugeValue,
		},
		logger:    logger,
		instances: instances,
	}, nil
}

// Update reads and exposes container stats.
func (c *containerCollector) Update(ch chan<- prometheus.Metric) error {
	scrape := *c

	return collectInstances(ch, "container", c.instances, func(instance pdcs.PodmanInstance) error {
		reports, err := pdcs.Containers(instance)
		if err != nil {
			return err
		}

		statReports, err := pdcs.ContainersStats(instance)
		if err != nil {
			return err
		}

		statsByID := indexContainerStats(statReports)
		for _, rep := range reports {
			scrape.collectContainer(ch, instance.Name, rep, statsByID[rep.ID])
		}

		return nil
	})
}

func (c *containerCollector) collectContainer(
	ch chan<- prometheus.Metric,
	instance string,
	rep pdcs.Container,
	cntStat *pdcs.ContainerStat,
) {
	info := c.getContainerDescLabel(rep, instance)
	metrics := info

	if !enhanceAllMetrics {
		metrics = metricLabels{
			labels:      []string{labelID, labelPodID, labelPodName},
			labelsValue: []string{rep.ID, rep.PodID, rep.PodName},
		}.withInstance(instance)
	}

	infoDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "info"),
		"Container information.",
		info.labels, nil,
	)

	c.info.desc = infoDesc

	ch <- c.info.mustNewConstMetric(1, info.labelsValue...)

	c.updateInfo(ch, &rep, metrics)
	c.updateStats(ch, cntStat, metrics)
}

func (c *containerCollector) updateInfo(
	ch chan<- prometheus.Metric,
	rep *pdcs.Container,
	metrics metricLabels,
) {
	stateDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "state"),
		//nolint:lll
		"Container current state (-1=unknown,0=created,1=initialized,2=running,3=stopped,4=paused,5=exited,6=removing,7=stopping).",
		metrics.labels, nil,
	)

	healthDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "health"),
		"Container current health (-1=unknown,0=healthy,1=unhealthy,2=starting).",
		metrics.labels, nil,
	)

	createdDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "created_seconds"),
		"Container creation time in unixtime.",
		metrics.labels, nil,
	)

	startedDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "started_seconds"),
		"Container started time in unixtime.",
		metrics.labels, nil,
	)

	exitedDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "exited_seconds"),
		"Container exited time in unixtime.",
		metrics.labels, nil,
	)

	exitedCodeDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "exit_code"),
		"Container exit code, if the container has not exited or restarted then the exit code will be 0.",
		metrics.labels, nil,
	)

	rwSizeDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "rw_size_bytes"),
		"Container top read-write layer size in bytes.",
		metrics.labels, nil,
	)

	rootFsSizeDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "rootfs_size_bytes"),
		"Container root filesystem size in bytes.",
		metrics.labels, nil,
	)

	c.state.desc = stateDesc
	c.health.desc = healthDesc
	c.created.desc = createdDesc
	c.started.desc = startedDesc
	c.exited.desc = exitedDesc
	c.exitCode.desc = exitedCodeDesc
	c.rwSize.desc = rwSizeDesc
	c.rootFsSize.desc = rootFsSizeDesc

	ch <- c.state.mustNewConstMetric(float64(rep.State), metrics.labelsValue...)

	ch <- c.health.mustNewConstMetric(float64(rep.Health), metrics.labelsValue...)

	ch <- c.created.mustNewConstMetric(float64(rep.Created), metrics.labelsValue...)

	ch <- c.started.mustNewConstMetric(float64(rep.Started), metrics.labelsValue...)

	ch <- c.exited.mustNewConstMetric(float64(rep.Exited), metrics.labelsValue...)

	ch <- c.exitCode.mustNewConstMetric(float64(rep.ExitCode), metrics.labelsValue...)

	ch <- c.rwSize.mustNewConstMetric(float64(rep.RwSize), metrics.labelsValue...)

	ch <- c.rootFsSize.mustNewConstMetric(float64(rep.RootFsSize), metrics.labelsValue...)
}

func (c *containerCollector) updateStats(
	ch chan<- prometheus.Metric,
	cntStat *pdcs.ContainerStat,
	metrics metricLabels,
) {
	pidsDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "pids"),
		"Container pid number.",
		metrics.labels, nil,
	)

	cpuDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "cpu_seconds_total"),
		"total CPU time spent for container in seconds.",
		metrics.labels, nil,
	)

	cpuSystemDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "cpu_system_seconds_total"),
		"total system CPU time spent for container in seconds.",
		metrics.labels, nil,
	)

	memUsageDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "mem_usage_bytes"),
		"Container memory usage.",
		metrics.labels, nil,
	)

	memLimitDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "mem_limit_bytes"),
		"Container memory limit.",
		metrics.labels, nil,
	)

	netInputDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "net_input_total"),
		"Container network input in bytes.",
		metrics.labels, nil,
	)

	netInputDroppedDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "net_input_dropped_total"),
		"Container network input dropped.",
		metrics.labels, nil,
	)

	netInputErrorsDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "net_input_errors_total"),
		"Container network input errors.",
		metrics.labels, nil,
	)

	netInputPacketsDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "net_input_packets_total"),
		"Container network input packets.",
		metrics.labels, nil,
	)

	netOutputDroppedDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "net_output_dropped_total"),
		"Container network output dropped.",
		metrics.labels, nil,
	)

	netOutputErrorsDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "net_output_errors_total"),
		"Container network output errors.",
		metrics.labels, nil,
	)

	netOutputPacketsDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "net_output_packets_total"),
		"Container network output packets.",
		metrics.labels, nil,
	)

	netOutputDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "net_output_total"),
		"Container network output in bytes.",
		metrics.labels, nil,
	)

	blockInputDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "block_input_total"),
		"Container block input in bytes.",
		metrics.labels, nil,
	)

	blockOutputDesc := prometheus.NewDesc(
		prometheus.BuildFQName(namespace, "container", "block_output_total"),
		"Container block output in bytes.",
		metrics.labels, nil,
	)

	c.pids.desc = pidsDesc
	c.cpu.desc = cpuDesc
	c.cpuSystem.desc = cpuSystemDesc
	c.memUsage.desc = memUsageDesc
	c.memLimit.desc = memLimitDesc
	c.netInput.desc = netInputDesc
	c.netInputDropped.desc = netInputDroppedDesc
	c.netInputErrors.desc = netInputErrorsDesc
	c.netInputPackets.desc = netInputPacketsDesc
	c.netOutput.desc = netOutputDesc
	c.netOutputDropped.desc = netOutputDroppedDesc
	c.netOutputErrors.desc = netOutputErrorsDesc
	c.netOutputPackets.desc = netOutputPacketsDesc
	c.blockInput.desc = blockInputDesc
	c.blockOutput.desc = blockOutputDesc

	if cntStat != nil {
		ch <- c.pids.mustNewConstMetric(float64(cntStat.PIDs), metrics.labelsValue...)

		ch <- c.cpu.mustNewConstMetric(cntStat.CPU, metrics.labelsValue...)

		ch <- c.cpuSystem.mustNewConstMetric(cntStat.CPUSystem, metrics.labelsValue...)

		ch <- c.memUsage.mustNewConstMetric(float64(cntStat.MemUsage), metrics.labelsValue...)

		ch <- c.memLimit.mustNewConstMetric(float64(cntStat.MemLimit), metrics.labelsValue...)

		ch <- c.netInput.mustNewConstMetric(float64(cntStat.NetInput), metrics.labelsValue...)

		ch <- c.netInputDropped.mustNewConstMetric(float64(cntStat.NetInputDropped), metrics.labelsValue...)

		ch <- c.netInputErrors.mustNewConstMetric(float64(cntStat.NetInputErrors), metrics.labelsValue...)

		ch <- c.netInputPackets.mustNewConstMetric(float64(cntStat.NetInputPackets), metrics.labelsValue...)

		ch <- c.netOutput.mustNewConstMetric(float64(cntStat.NetOutput), metrics.labelsValue...)

		ch <- c.netOutputDropped.mustNewConstMetric(float64(cntStat.NetOutputDropped), metrics.labelsValue...)

		ch <- c.netOutputErrors.mustNewConstMetric(float64(cntStat.NetOutputErrors), metrics.labelsValue...)

		ch <- c.netOutputPackets.mustNewConstMetric(float64(cntStat.NetOutputPackets), metrics.labelsValue...)

		ch <- c.blockInput.mustNewConstMetric(float64(cntStat.BlockInput), metrics.labelsValue...)

		ch <- c.blockOutput.mustNewConstMetric(float64(cntStat.BlockOutput), metrics.labelsValue...)
	}
}

func (c *containerCollector) getContainerDescLabel(rep pdcs.Container, instance string) metricLabels {
	containerLabels := containerDefaultLabels
	containerLabelsValue := []string{rep.ID, rep.Name, rep.Image, rep.ImageID, rep.Ports, rep.PodID, rep.PodName} //nolint:lll

	return metricLabels{labels: containerLabels, labelsValue: containerLabelsValue}.withExtraLabels(rep.Labels, instance)
}

func indexContainerStats(stats []pdcs.ContainerStat) map[string]*pdcs.ContainerStat {
	byID := make(map[string]*pdcs.ContainerStat, len(stats))

	for i := range stats {
		stat := &stats[i]
		// Preserve the first match if Podman returns duplicate IDs.
		if _, found := byID[stat.ID]; !found {
			byID[stat.ID] = stat
		}
	}

	return byID
}
