package exporter

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/containers/prometheus-podman-exporter/collector"
	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/common/promslog"
	"github.com/prometheus/common/version"
	"github.com/prometheus/exporter-toolkit/web"
	"github.com/spf13/cobra"
)

var (
	errInvalidTimeoutDuration = errors.New("duration/timeout must be greater than zero")
)

type exporterOptions struct {
	debug                     bool
	webListen                 []string
	webMaxRequests            int
	webTelemetryPath          string
	webDisableExporterMetrics bool
	webConfigFile             string
	cacheDuration             time.Duration
	containerStatsTimeout     time.Duration
	enableAll                 bool
	storeLabels               bool
	whiteListedLabels         string
	enableImages              bool
	enablePods                bool
	enableVolumes             bool
	enableNetworks            bool
	enableSystem              bool
	enableDiskUsage           bool
	enhanceMetrics            bool
	podmanSockets             map[string]string
}

// Start starts prometheus exporter.
func Start(cmd *cobra.Command, _ []string) error {
	// setup exporter
	logLevel := "info"
	promlogConfig := &promslog.Config{Level: promslog.NewLevel()}

	cmdOptions, err := parseOptions(cmd)
	if err != nil {
		return err
	}

	if cmdOptions.debug {
		logLevel = "debug"
	}

	err = promlogConfig.Level.Set(logLevel)
	if err != nil {
		return err
	}

	if cmdOptions.cacheDuration <= 0 || cmdOptions.containerStatsTimeout <= 0 {
		return errInvalidTimeoutDuration
	}

	logger := promslog.New(promlogConfig)

	setEnabledCollectors(cmdOptions)

	logger.Info("starting podman-prometheus-exporter", "version", version.Info())
	logger.Info("metrics", "enhanced", cmdOptions.enhanceMetrics)

	ctx, stop := signal.NotifyContext(commandContext(cmd), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Keep the Podman connections available while active scrapes drain.
	workerCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()

	stopStartupCancel := context.AfterFunc(ctx, cancel)
	defer stopStartupCancel()

	instances, err := pdcs.NewRegistry(workerCtx, cmdOptions.podmanSockets, cmdOptions.containerStatsTimeout)
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	mux.Handle(
		cmdOptions.webTelemetryPath,
		newHandler(cmdOptions.webDisableExporterMetrics, cmdOptions.webMaxRequests, logger, instances),
	)

	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_, err := w.Write([]byte(`<html>
			<head><title>Podman Exporter</title></head>
			<body>
			<h1>Podman Exporter</h1>
			<p><a href="` + "/metrics" + `">Metrics</a></p>
			</body>
			</html>`))
		if err != nil {
			logger.Warn("failed to write index page", "err", err)
		}
	})

	wait := pdcs.StartWorkers(workerCtx, logger, instances, cmdOptions.cacheDuration,
		cmdOptions.enableAll || cmdOptions.enableImages, cmdOptions.enableAll || cmdOptions.enableDiskUsage)

	stopStartupCancel()

	defer func() {
		cancel()
		wait()
	}()

	logger.Info("Listening on", "addresses", cmdOptions.webListen)

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 3 * time.Second, //nolint:mnd
	}
	serverSystemd := false
	serverWebListen := cmdOptions.webListen

	toolkitFlag := new(web.FlagConfig)
	toolkitFlag.WebSystemdSocket = &serverSystemd
	toolkitFlag.WebListenAddresses = &serverWebListen
	toolkitFlag.WebConfigFile = &cmdOptions.webConfigFile

	return serve(ctx, server, func() error { return web.ListenAndServe(server, toolkitFlag, logger) })
}

// Cobra only supplies a default context when the command runs through Execute.
func commandContext(cmd *cobra.Command) context.Context {
	ctx := cmd.Context()
	if ctx == nil {
		return context.Background()
	}

	return ctx
}

func serve(ctx context.Context, server *http.Server, listen func() error) error {
	done := make(chan error, 1)
	go func() { done <- listen() }()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}

	const gracePeriod = 10 * time.Second

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), gracePeriod)
	defer cancel()

	err := server.Shutdown(shutdownCtx)
	if err != nil {
		return errors.Join(err, server.Close())
	}

	err = <-done
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}

	return err
}

func setEnabledCollectors(opts *exporterOptions) {
	enList := []string{"container"}

	collector.RegisterVariableLabels(opts.storeLabels, opts.whiteListedLabels, opts.enhanceMetrics)

	if opts.enableAll {
		enList = append(enList, "pod")
		enList = append(enList, "image")
		enList = append(enList, "volume")
		enList = append(enList, "network")
		enList = append(enList, "system")
		enList = append(enList, "disk_usage")
	} else {
		enList = append(enList, getEnabledCollectors(opts)...)
	}

	// set podman collector state
	for _, col := range enList {
		collector.SetPodmanCollectorState(col, true)
	}
}

func getEnabledCollectors(opts *exporterOptions) []string {
	enCollectors := make([]string, 0)

	if opts.enableImages {
		enCollectors = append(enCollectors, "image")
	}

	if opts.enablePods {
		enCollectors = append(enCollectors, "pod")
	}

	if opts.enableVolumes {
		enCollectors = append(enCollectors, "volume")
	}

	if opts.enableNetworks {
		enCollectors = append(enCollectors, "network")
	}

	if opts.enableSystem {
		enCollectors = append(enCollectors, "system")
	}

	if opts.enableDiskUsage {
		enCollectors = append(enCollectors, "disk_usage")
	}

	return enCollectors
}

func parseOptions(cmd *cobra.Command) (*exporterOptions, error) { //nolint:cyclop
	debug, err := cmd.Flags().GetBool("debug")
	if err != nil {
		return nil, err
	}

	webListen, err := cmd.Flags().GetStringArray("web.listen-address")
	if err != nil {
		return nil, err
	}

	webMaxRequests, err := cmd.Flags().GetInt("web.max-requests")
	if err != nil {
		return nil, err
	}

	webTelemetryPath, err := cmd.Flags().GetString("web.telemetry-path")
	if err != nil {
		return nil, err
	}

	webDisableExporterMetrics, err := cmd.Flags().GetBool("web.disable-exporter-metrics")
	if err != nil {
		return nil, err
	}

	webConfigFile, err := cmd.Flags().GetString("web.config.file")
	if err != nil {
		return nil, err
	}

	enableAll, err := cmd.Flags().GetBool("collector.enable-all")
	if err != nil {
		return nil, err
	}

	storeLabels, err := cmd.Flags().GetBool("collector.store-labels")
	if err != nil {
		return nil, err
	}

	whiteListedLabels, err := cmd.Flags().GetString("collector.whitelisted-labels")
	if err != nil {
		return nil, err
	}

	enableImages, err := cmd.Flags().GetBool("collector.image")
	if err != nil {
		return nil, err
	}

	enablePods, err := cmd.Flags().GetBool("collector.pod")
	if err != nil {
		return nil, err
	}

	enableVolumes, err := cmd.Flags().GetBool("collector.volume")
	if err != nil {
		return nil, err
	}

	enableNetworks, err := cmd.Flags().GetBool("collector.network")
	if err != nil {
		return nil, err
	}

	enableSystem, err := cmd.Flags().GetBool("collector.system")
	if err != nil {
		return nil, err
	}

	enableDiskUsage, err := cmd.Flags().GetBool("collector.disk-usage")
	if err != nil {
		return nil, err
	}

	cacheDuration, err := cmd.Flags().GetDuration("collector.cache-duration")
	if err != nil {
		return nil, fmt.Errorf("%w %w", errInvalidTimeoutDuration, err)
	}

	containerStatsTimeout, err := cmd.Flags().GetDuration("collector.container-stats-timeout")
	if err != nil {
		return nil, fmt.Errorf("%w %w", errInvalidTimeoutDuration, err)
	}

	enhanceMetrics, err := cmd.Flags().GetBool("collector.enhance-metrics")
	if err != nil {
		return nil, err
	}

	podmanSockets, err := cmd.Flags().GetStringToString("podman.sockets")
	if err != nil {
		return nil, err
	}

	return &exporterOptions{
		debug:                     debug,
		webListen:                 webListen,
		webMaxRequests:            webMaxRequests,
		webTelemetryPath:          webTelemetryPath,
		webDisableExporterMetrics: webDisableExporterMetrics,
		webConfigFile:             webConfigFile,
		enableAll:                 enableAll,
		containerStatsTimeout:     containerStatsTimeout,
		storeLabels:               storeLabels,
		whiteListedLabels:         whiteListedLabels,
		enableImages:              enableImages,
		enablePods:                enablePods,
		enableVolumes:             enableVolumes,
		enableNetworks:            enableNetworks,
		enableSystem:              enableSystem,
		enableDiskUsage:           enableDiskUsage,
		cacheDuration:             cacheDuration,
		enhanceMetrics:            enhanceMetrics,
		podmanSockets:             podmanSockets,
	}, nil
}
