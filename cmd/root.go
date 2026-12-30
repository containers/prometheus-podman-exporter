package cmd

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/containers/prometheus-podman-exporter/exporter"
	"github.com/prometheus/common/version"
	"github.com/spf13/cobra"
)

const (
	maxRequest                   int           = 40
	cacheDuration                time.Duration = time.Hour
	defaultContainerStatsTimeout time.Duration = time.Second
)

var (
	buildVersion  string
	buildRevision string
	buildBranch   string
)

// rootCmd represents the base command when called without any subcommands.
var rootCmd = &cobra.Command{
	Use:   "prometheus-podman-exporter",
	Short: "prometheus-podman-exporter",
	Long: `Prometheus exporter for podman exposing containers, pods, images,
volumes and networks information.`,
	PreRunE: preRun,
	Run:     run,
}

func preRun(cmd *cobra.Command, _ []string) error {
	version.Version = buildVersion
	version.Revision = buildRevision
	version.Branch = buildBranch

	printVersion, err := cmd.Flags().GetBool("version")
	if err != nil {
		return err
	}

	if printVersion {
		fmt.Println(cmd.Use, version.Info()) //nolint:forbidigo
		os.Exit(1)
	}

	return nil
}

func run(cmd *cobra.Command, args []string) {
	err := exporter.Start(cmd, args)
	if err != nil {
		log.Print(err.Error())
		os.Exit(1)
	}
}

// Execute adds all child commands to the root command and sets flags appropriately.
func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		log.Print(err.Error())
		os.Exit(1)
	}
}

func init() {
	rootCmd.Flags().BoolP("debug", "d", false,
		"Set log level to debug.")

	rootCmd.Flags().BoolP("version", "", false,
		"Print version and exit.")

	rootCmd.Flags().StringP("web.config.file", "", "",
		"[EXPERIMENTAL] Path to configuration file that can enable TLS or authentication.")

	rootCmd.Flags().StringArrayP("web.listen-address", "l", []string{":9882"},
		"Addresses on which to expose metrics and web interface.")

	rootCmd.Flags().StringP("web.telemetry-path", "p", "/metrics",
		"Path under which to expose metrics.")

	rootCmd.Flags().BoolP("web.disable-exporter-metrics", "e", false,
		"Exclude exporter metrics (promhttp_*, process_*, go_*, "+
			"podman_instance_up, podman_cache_*, podman_api_*).")

	rootCmd.Flags().IntP("web.max-requests", "m", maxRequest,
		"Maximum number of parallel scrape requests. Use 0 to disable")

	rootCmd.Flags().BoolP("collector.enable-all", "a", false,
		"Enable all collectors by default.")

	rootCmd.Flags().BoolP("collector.image", "i", false,
		"Enable image collector.")

	rootCmd.Flags().BoolP("collector.pod", "o", false,
		"Enable pod collector.")

	rootCmd.Flags().BoolP("collector.volume", "v", false,
		"Enable volume collector.")

	rootCmd.Flags().BoolP("collector.network", "n", false,
		"Enable network collector.")

	rootCmd.Flags().BoolP("collector.system", "s", false,
		"Enable system collector.")

	rootCmd.Flags().BoolP("collector.disk-usage", "u", false,
		"Enable disk usage collector.")

	rootCmd.Flags().BoolP("collector.store-labels", "b", false,
		"Convert pod/container/image labels on prometheus metrics for each pod/container/image.")

	rootCmd.Flags().StringP("collector.whitelisted-labels", "w", "",
		"Comma separated list of pod/container/image labels to be converted\n"+
			"to labels on prometheus metrics for each pod/container/image.\n"+
			"collector.store_labels must be set to false for this to take effect.")

	rootCmd.Flags().Duration("collector.cache-duration", cacheDuration,
		"Cache duration to retrieve container size and disk usage, and refresh the caches.")

	rootCmd.Flags().Duration("collector.container-stats-timeout", defaultContainerStatsTimeout,
		"Timeout for collecting container statistics.")

	rootCmd.Flags().BoolP("collector.enhance-metrics", "", false,
		"enhance all metrics with the same field as for their podman_<...>_info metrics.")

	rootCmd.Flags().StringToStringP("podman.sockets", "", nil,
		"Use podman socket instead of libpod library")
}
