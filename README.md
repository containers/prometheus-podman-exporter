# prometheus-podman-exporter

![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)
![GitHub release (latest SemVer)](https://img.shields.io/github/v/release/containers/prometheus-podman-exporter)
[![Go Report](https://img.shields.io/badge/go%20report-A%2B-brightgreen.svg)](https://goreportcard.com/report/github.com/containers/prometheus-podman-exporter)
![Go](https://github.com/containers/prometheus-podman-exporter/workflows/Go/badge.svg)

Prometheus exporter for podman environment exposing containers, pods, images, volumes and networks information.

By default, prometheus-podman-exporter uses the podman (libpod) library to fetch statistics from the local Podman instance, so there is no need to enable the `podman.socket` service unless using the container image.

Alternatively, it can collect metrics from one or more Podman instances through their API sockets using the `--podman.sockets` flag.

- [**Compatibility matrix**](#compatibility-matrix-with-podman)
- [**Installation**](#installation)
- [**Usage and Options**](#usage-and-options)
- [**Collectors**](#collectors)
- [**License**](#license)

## Compatibility matrix

| Exporter  | Podman |
| --------- | ------ |
| v2        | v6     |
| >= 1.11.y | v5.x.y |
| <= 1.10.x | v4.x.y |

## Installation

Building from source, using container image or installing packaged versions are detailed in [install guide](install.md).

## Usage and Options

```shell
Usage:
  prometheus-podman-exporter [flags]

Flags:
      --collector.cache-duration duration            Cache duration to retrieve container size and disk usage, and refresh the caches. (default 1h0m0s)
      --collector.container-stats-timeout duration   Timeout for collecting container statistics. (default 1s)
  -u, --collector.disk-usage                         Enable disk usage collector.
  -a, --collector.enable-all                         Enable all collectors by default.
      --collector.enhance-metrics                    enhance all metrics with the same field as for their podman_<...>_info metrics.
  -i, --collector.image                              Enable image collector.
  -n, --collector.network                            Enable network collector.
  -o, --collector.pod                                Enable pod collector.
  -b, --collector.store-labels                       Convert pod/container/image labels on prometheus metrics for each pod/container/image.
  -s, --collector.system                             Enable system collector.
  -v, --collector.volume                             Enable volume collector.
  -w, --collector.whitelisted-labels string          Comma separated list of pod/container/image labels to be converted
                                                     to labels on prometheus metrics for each pod/container/image.
                                                     collector.store_labels must be set to false for this to take effect.
  -d, --debug                                        Set log level to debug.
  -h, --help                                         help for prometheus-podman-exporter
      --podman.sockets stringToString                Use podman socket instead of libpod library (default [])
      --version                                      Print version and exit.
      --web.config.file string                       [EXPERIMENTAL] Path to configuration file that can enable TLS or authentication.
  -e, --web.disable-exporter-metrics                 Exclude exporter metrics (promhttp_*, process_*, go_*, podman_instance_up, podman_cache_*, podman_api_*).
  -l, --web.listen-address stringArray               Addresses on which to expose metrics and web interface. (default [:9882])
  -m, --web.max-requests int                         Maximum number of parallel scrape requests. Use 0 to disable (default 40)
  -p, --web.telemetry-path string                    Path under which to expose metrics. (default "/metrics")
```

By default only container collector is enabled, in order to enable all collectors use `--collector.enable-all` or use `--collector.enable-<name>` flag to enable other collector.

`Example:` enable all available collectors:

```shell
$ ./bin/prometheus-podman-exporter --collector.enable-all
```

Container statistics collection times out after one second by default. For hosts where collection takes longer, configure the timeout with `--collector.container-stats-timeout`, for example `--collector.container-stats-timeout=5s`.

The exporter uses plain HTTP without any form of authentication to expose the metrics by default.
Use `--web.config.file` with a configuration file to use TLS for confidentiality and/or to enable authentication.
Visit [this page](https://github.com/prometheus/exporter-toolkit/blob/master/docs/web-configuration.md) for more information about the syntax of the configuration file.

### Multiple Podman Instances

By default, the exporter uses the local libpod library to collect metrics. No Podman socket is required in this mode.

To monitor Podman instances through their API sockets, use the `--podman.sockets` flag. Each socket must be assigned a unique name, which is used as the `podman_instance` label in exported metrics.

For example, to monitor a rootless Podman instance:

```bash
$ ./bin/prometheus-podman-exporter \
    --podman.sockets local=unix:///run/user/1000/podman/podman.sock
```

Multiple Podman instances can be configured by providing multiple name-to-socket mappings:

```bash
$ ./bin/prometheus-podman-exporter \
    --podman.sockets local=unix:///run/user/1000/podman/podman.sock,worker=unix:///run/user/1001/podman/podman.sock
```

The exporter collects metrics from all configured instances and adds a `podman_instance` label to distinguish them.

For example:

```shell
podman_container_info{podman_instance="local",name="web"} 1
podman_container_info{podman_instance="worker",name="database"} 1
# HELP podman_scrape_collector_instance_success Whether a collector succeeded for a named Podman instance.
# TYPE podman_scrape_collector_instance_success gauge
podman_scrape_collector_instance_success{collector="container",podman_instance="local"} 1
podman_scrape_collector_instance_success{collector="container",podman_instance="worker"} 1
```

When `--podman.sockets` is configured, the exporter monitors only the specified socket instances. It does not additionally collect metrics from the local libpod instance.

Make sure the exporter process has permission to access all configured Podman sockets.

If a collector fails on one socket during a scrape, it continues collecting from
the other sockets. Check `podman_scrape_collector_instance_success{collector="container",podman_instance="worker"}`
for the result on a specific socket (1 for success, 0 for failure).
The aggregate `podman_scrape_collector_success` is 0 if any instance fails.

The exporter starts even when some or all configured sockets are unavailable.
It checks Unix and TCP sockets in parallel and starts SSH connections in the
background. Failed connections retry after 1, 2, 4, 8, 16, then 30 seconds,
with subsequent retries every 30 seconds.

If an established socket drops, the exporter detects the loss on a Podman
request, a cache refresh, or the end of the image event stream. It reconnects
in the background using the same retry schedule. Other instances continue
serving metrics. A Podman API error or a container stats deadline alone does
not trigger a reconnect.

While a socket is unavailable, its `podman_instance_up` and per-collector
success metrics are 0. Once it connects, the exporter refreshes its enabled
caches and restarts the image event stream if enabled. No restart is needed.
An empty instance name or unsupported URI scheme still prevents startup.

On SIGINT or SIGTERM, the exporter allows up to 10 seconds for active HTTP
requests to finish before closing connections and stopping cache workers.

## Exporter health metrics

These metrics are enabled by default. Each named socket has a `podman_instance`
label. Local libpod metrics omit this label. Use `--web.disable-exporter-metrics`
to hide the six metrics below along with the Go, process, and HTTP metrics.

| Metric | Type | Meaning |
| --- | --- | --- |
| `podman_instance_up` | Gauge | 1 if the last Podman request succeeded on the current connection, 0 when disconnected, after a failure, or before the first request. |
| `podman_cache_last_refresh_timestamp_seconds` | Gauge | Unix timestamp of the last successful refresh per cache, or 0 before the first success. |
| `podman_cache_refresh_errors_total` | Counter | Failed refreshes per cache. |
| `podman_cache_entries` | Gauge | Current entries per cache. |
| `podman_api_request_duration_seconds` | Histogram | Time spent per Podman operation, including failed calls and the wait for container statistics. |
| `podman_api_request_errors_total` | Counter | Failed requests per operation, including timeouts and errors returned in statistics reports. |

The exporter uses existing requests to measure availability. A scrape that reads
only cached data can show an earlier result. A successful operation can also
follow a failed one in the same scrape. Check the per-collector success metrics
and request error counters when diagnosing partial failures.

The `cache` label identifies `container_size`, `image`, or `disk_usage`. A failed
refresh keeps the previous container sizes but clears the image or disk usage
cache. Disk usage stores one summary. The image cache counts deduplicated image
records and refreshes on image events, so its timestamp can remain unchanged
while images are idle.

The `operation` label identifies `container_list`, `container_list_size`,
`container_stats`, `image_list`, `system_df`, `network_list`, `pod_ps`,
`volume_list`, or `info`. Long-lived event streams are excluded. Cache and
operation series appear after their first attempt and remain visible on
filtered scrapes. Counters reset when the exporter restarts.

### Example scrape output

Selected samples from a named socket, with histogram buckets omitted for brevity.

```shell
# HELP podman_instance_up Whether the most recent completed Podman API request succeeded.
# TYPE podman_instance_up gauge
podman_instance_up{podman_instance="worker"} 1
# HELP podman_cache_last_refresh_timestamp_seconds Unix timestamp of the last successful cache refresh, or zero before the first success.
# TYPE podman_cache_last_refresh_timestamp_seconds gauge
podman_cache_last_refresh_timestamp_seconds{cache="container_size",podman_instance="worker"} 1798611800
# HELP podman_cache_refresh_errors_total Number of failed cache refreshes.
# TYPE podman_cache_refresh_errors_total counter
podman_cache_refresh_errors_total{cache="container_size",podman_instance="worker"} 0
# HELP podman_cache_entries Number of entries currently stored in the cache.
# TYPE podman_cache_entries gauge
podman_cache_entries{cache="container_size",podman_instance="worker"} 4
# HELP podman_api_request_duration_seconds Duration of completed Podman API requests in seconds.
# TYPE podman_api_request_duration_seconds histogram
podman_api_request_duration_seconds_sum{operation="container_stats",podman_instance="worker"} 0.25
podman_api_request_duration_seconds_count{operation="container_stats",podman_instance="worker"} 5
# HELP podman_api_request_errors_total Number of failed Podman API requests.
# TYPE podman_api_request_errors_total counter
podman_api_request_errors_total{operation="container_stats",podman_instance="worker"} 0
```

## Collectors
The table below list all existing collector and their description.

| Name      | Description |
| --------- | ----------- |
| container | exposes containers information
| image     | exposes images information
| network   | exposes networks information
| pod       | exposes pod information
| volume    | exposes volume information
| system    | exposes system (host) information
| disk_usage | exposes disk usage information

### Filter collectors per scrape

Use `collect[]` once for each enabled collector to include in a scrape.
For example, with the image collector enabled, request
`/metrics?collect[]=container&collect[]=image` to collect only container and image metrics.
Omit the parameter to run all enabled collectors. Empty, unknown, or disabled
collector names return HTTP 400. Filtered and unfiltered scrapes share the
`--web.max-requests` limit.

### Collectors examples output

#### `container`

```shell
# HELP podman_container_info Container information.
# TYPE podman_container_info gauge
podman_container_info{id="19286a13dc23",image="docker.io/library/sonarqube:latest",image_id="6d79dc68eeb4",name="sonar01",pod_id="",pod_name="",ports="0.0.0.0:9000->9000/tcp"} 1
podman_container_info{id="482113b805f7",image="docker.io/library/httpd:latest",image_id="10e58ed1b203",name="web_server",pod_id="",pod_name="",ports="0.0.0.0:8000->80/tcp"} 1

# HELP podman_container_state Container current state (-1=unknown,0=created,1=initialized,2=running,3=stopped,4=paused,5=exited,6=removing,7=stopping).
# TYPE podman_container_state gauge
podman_container_state{id="19286a13dc23",pod_id="",pod_name=""} 2
podman_container_state{id="482113b805f7",pod_id="",pod_name=""} 4

# HELP podman_container_health Container current health (-1=unknown,0=healthy,1=unhealthy,2=starting).
# TYPE podman_container_health gauge
podman_container_health{id="19286a13dc23",pod_id="",pod_name=""} -1
podman_container_health{id="482113b805f7",pod_id="",pod_name=""} 0

# HELP podman_container_block_input_total Container block input.
# TYPE podman_container_block_input_total counter
podman_container_block_input_total{id="19286a13dc23",pod_id="",pod_name=""} 49152
podman_container_block_input_total{id="482113b805f7",pod_id="",pod_name=""} 0

# HELP podman_container_block_output_total Container block output.
# TYPE podman_container_block_output_total counter
podman_container_block_output_total{id="19286a13dc23",pod_id="",pod_name=""} 1.790976e+06
podman_container_block_output_total{id="482113b805f7",pod_id="",pod_name=""} 8192

# HELP podman_container_cpu_seconds_total total CPU time spent for container in seconds.
# TYPE podman_container_cpu_seconds_total counter
podman_container_cpu_seconds_total{id="19286a13dc23",pod_id="",pod_name=""} 83.231904
podman_container_cpu_seconds_total{id="482113b805f7",pod_id="",pod_name=""} 0.069712

# HELP podman_container_cpu_system_seconds_total total system CPU time spent for container in seconds.
# TYPE podman_container_cpu_system_seconds_total counter
podman_container_cpu_system_seconds_total{id="19286a13dc23",pod_id="",pod_name=""} 0.007993418
podman_container_cpu_system_seconds_total{id="482113b805f7",pod_id="",pod_name=""} 4.8591e-05

# HELP podman_container_created_seconds Container creation time in unixtime.
# TYPE podman_container_created_seconds gauge
podman_container_created_seconds{id="19286a13dc23",pod_id="",pod_name=""} 1.655859887e+09
podman_container_created_seconds{id="482113b805f7",pod_id="",pod_name=""} 1.655859728e+09

# HELP podman_container_started_seconds Container started time in unixtime.
# TYPE podman_container_started_seconds gauge
podman_container_started_seconds{id="19286a13dc23",pod_id="",pod_name=""} 1.659253804e+09
podman_container_started_seconds{id="482113b805f7",pod_id="",pod_name=""} 1.659253804e+09

# HELP podman_container_exit_code Container exit code, if the container has not exited or restarted then the exit code will be 0.
# TYPE podman_container_exit_code gauge
podman_container_exit_code{id="19286a13dc23",pod_id="",pod_name=""} 130
podman_container_exit_code{id="482113b805f7",pod_id="",pod_name=""} 0

# HELP podman_container_exited_seconds Container exited time in unixtime.
# TYPE podman_container_exited_seconds gauge
podman_container_exited_seconds{id="19286a13dc23",pod_id="",pod_name=""} 1.659253805e+09
podman_container_exited_seconds{id="482113b805f7",pod_id="",pod_name=""} 1.659253805e+09

# HELP podman_container_mem_limit_bytes Container memory limit.
# TYPE podman_container_mem_limit_bytes gauge
podman_container_mem_limit_bytes{id="19286a13dc23",pod_id="",pod_name=""} 9.713655808e+09
podman_container_mem_limit_bytes{id="482113b805f7",pod_id="",pod_name=""} 9.713655808e+09

# HELP podman_container_mem_usage_bytes Container memory usage.
# TYPE podman_container_mem_usage_bytes gauge
podman_container_mem_usage_bytes{id="19286a13dc23",pod_id="",pod_name=""} 1.029062656e+09
podman_container_mem_usage_bytes{id="482113b805f7",pod_id="",pod_name=""} 2.748416e+06

# HELP podman_container_net_input_dropped_total Container network input dropped.
# TYPE podman_container_net_input_dropped_total counter
podman_container_net_input_dropped_total{id="19286a13dc23",pod_id="",pod_name=""} 0
podman_container_net_input_dropped_total{id="482113b805f7",pod_id="",pod_name=""} 0

# HELP podman_container_net_input_errors_total Container network input errors.
# TYPE podman_container_net_input_errors_total counter
podman_container_net_input_errors_total{id="19286a13dc23",pod_id="",pod_name=""} 0
podman_container_net_input_errors_total{id="482113b805f7",pod_id="",pod_name=""} 0

# HELP podman_container_net_input_packets_total Container network input packets.
# TYPE podman_container_net_input_packets_total counter
podman_container_net_input_packets_total{id="19286a13dc23",pod_id="",pod_name=""} 26
podman_container_net_input_packets_total{id="482113b805f7",pod_id="",pod_name=""} 0

# HELP podman_container_net_input_total Container network input.
# TYPE podman_container_net_input_total counter
podman_container_net_input_total{id="19286a13dc23",pod_id="",pod_name=""} 2060
podman_container_net_input_total{id="482113b805f7",pod_id="",pod_name=""} 0

# HELP podman_container_net_output_dropped_total Container network output dropped.
# TYPE podman_container_net_output_dropped_total counter
podman_container_net_output_dropped_total{id="19286a13dc23",pod_id="",pod_name=""} 0
podman_container_net_output_dropped_total{id="482113b805f7",pod_id="",pod_name=""} 0

# HELP podman_container_net_output_errors_total Container network output errors.
# TYPE podman_container_net_output_errors_total counter
podman_container_net_output_errors_total{id="19286a13dc23",pod_id="",pod_name=""} 0
podman_container_net_output_errors_total{id="482113b805f7",pod_id="",pod_name=""} 0

# HELP podman_container_net_output_packets_total Container network output packets.
# TYPE podman_container_net_output_packets_total counter
podman_container_net_output_packets_total{id="19286a13dc23",pod_id="",pod_name=""} 13
podman_container_net_output_packets_total{id="482113b805f7",pod_id="",pod_name=""} 0

# HELP podman_container_net_output_total Container network output.
# TYPE podman_container_net_output_total counter
podman_container_net_output_total{id="19286a13dc23",pod_id="",pod_name=""} 978
podman_container_net_output_total{id="482113b805f7",pod_id="",pod_name=""} 0

# HELP podman_container_pids Container pid number.
# TYPE podman_container_pids gauge
podman_container_pids{id="19286a13dc23",pod_id="",pod_name=""} 94
podman_container_pids{id="482113b805f7",pod_id="",pod_name=""} 82

# HELP podman_container_rootfs_size_bytes Container root filesystem size in bytes.
# TYPE podman_container_rootfs_size_bytes gauge
podman_container_rootfs_size_bytes{id="19286a13dc23",pod_id="",pod_name=""} 1.452382e+06
podman_container_rootfs_size_bytes{id="482113b805f7",pod_id="",pod_name=""} 1.135744e+06

# HELP podman_container_rw_size_bytes Container top read-write layer size in bytes.
# TYPE podman_container_rw_size_bytes gauge
podman_container_rw_size_bytes{id="19286a13dc23",pod_id="",pod_name=""} 26261
podman_container_rw_size_bytes{id="482113b805f7",pod_id="",pod_name=""} 3551
```

#### `pod`

```shell
# HELP podman_pod_state Pods current state current state (-1=unknown,0=created,1=error,2=exited,3=paused,4=running,5=degraded,6=stopped).
# TYPE podman_pod_state gauge
podman_pod_state{id="3e8bae64e9af"} 5
podman_pod_state{id="959a0a3530db"} 0
podman_pod_state{id="d05cda23085a"} 2

# HELP podman_pod_info Pod information
# TYPE podman_pod_info gauge
podman_pod_info{id="3e8bae64e9af",infra_id="dda983cc3ecf",name="pod01"} 1
podman_pod_info{id="959a0a3530db",infra_id="22e3d69be889",name="pod02"} 1
podman_pod_info{id="d05cda23085a",infra_id="390ac740fa80",name="pod03"} 1

# HELP podman_pod_containers Number of containers in a pod.
# TYPE podman_pod_containers gauge
podman_pod_containers{id="3e8bae64e9af"} 2
podman_pod_containers{id="959a0a3530db"} 1
podman_pod_containers{id="d05cda23085a"} 1

# HELP podman_pod_created_seconds Pods creation time in unixtime.
# TYPE podman_pod_created_seconds gauge
podman_pod_created_seconds{id="3e8bae64e9af"} 1.655859839e+09
podman_pod_created_seconds{id="959a0a3530db"} 1.655484892e+09
podman_pod_created_seconds{id="d05cda23085a"} 1.655489348e+09
```

#### `image`

```shell
# HELP podman_image_info Image information.
# TYPE podman_image_info gauge
podman_image_info{id="48565a8e6250",parent_id="",repository="docker.io/bitnami/prometheus",tag="latest",digest="sha256:4d7fdebe2a853aceb15019554b56e58055f7a746c0b4095eec869d5b6c11987e"} 1
podman_image_info{id="62aedd01bd85",parent_id="",repository="docker.io/library/busybox",tag="latest",digest="sha256:6d9ac9237a84afe1516540f40a0fafdc86859b2141954b4d643af7066d598b74"} 1
podman_image_info{id="75c013514322",parent_id="",repository="docker.io/library/sonarqube",tag="latest",digest="sha256:548f3d4246cda60c311a035620c26ea8fb21b3abc870c5806626a32ef936982b"} 1
podman_image_info{id="a45fa0117c2b",parent_id="",repository="localhost/podman-pause",tag="4.1.0-1651853754",digest="sha256:218169c5590870bb95c06e9f7e80ded58f6644c1974b0ca7f2c3405b74fc3b57"} 1
podman_image_info{id="b260a49eebf9",parent_id="",repository="docker.io/library/httpd",tag="latest",digest="sha256:ba846154ade27292d216cce2d21f1c7e589f3b66a4a643bff0cdd348efd17aa3"} 1
podman_image_info{id="c4b778290339",parent_id="b260a49eebf9",repository="docker.io/grafana/grafana",tag="latest",digest="sha256:7567a7c70a3c1d75aeeedc968d1304174a16651e55a60d1fb132a05e1e63a054"} 1

# HELP podman_image_created_seconds Image creation time in unixtime.
# TYPE podman_image_created_seconds gauge
podman_image_created_seconds{id="48565a8e6250",repository="docker.io/bitnami/prometheus",tag="latest"} 1.655436988e+09
podman_image_created_seconds{id="62aedd01bd85",repository="docker.io/library/busybox",tag="latest"} 1.654651161e+09
podman_image_created_seconds{id="75c013514322",repository="docker.io/library/sonarqube",tag="latest"} 1.654883091e+09
podman_image_created_seconds{id="a45fa0117c2b",repository="localhost/podman-pause",tag="4.1.0-1651853754"} 1.655484887e+09
podman_image_created_seconds{id="b260a49eebf9",repository="docker.io/library/httpd",tag="latest"} 1.655163309e+09
podman_image_created_seconds{id="c4b778290339",repository="docker.io/grafana/grafana",tag="latest"} 1.655132996e+09

# HELP podman_image_size Image size
# TYPE podman_image_size gauge
podman_image_size{id="48565a8e6250",repository="docker.io/bitnami/prometheus",tag="latest"} 5.11822059e+08
podman_image_size{id="62aedd01bd85",repository="docker.io/library/busybox",tag="latest"} 1.468102e+06
podman_image_size{id="75c013514322",repository="docker.io/library/sonarqube",tag="latest"} 5.35070053e+08
podman_image_size{id="a45fa0117c2b",repository="localhost/podman-pause",tag="4.1.0-1651853754"} 815742
podman_image_size{id="b260a49eebf9",repository="docker.io/library/httpd",tag="latest"} 1.49464899e+08
podman_image_size{id="c4b778290339",repository="docker.io/grafana/grafana",tag="latest"} 2.98969093e+08
```

#### `network`

```shell
# HELP podman_network_info Network information.
# TYPE podman_network_info gauge
podman_network_info{driver="bridge",id="2f259bab93aa",interface="podman0",labels="",name="podman"} 1
podman_network_info{driver="bridge",id="420272a98a4c",interface="podman3",labels="",name="network03"} 1
podman_network_info{driver="bridge",id="6eb310d4b0bb",interface="podman2",labels="",name="network02"} 1
podman_network_info{driver="bridge",id="a5a6391121a5",interface="podman1",labels="",name="network01"} 1
```

#### `volume`

```shell
# HELP podman_volume_info Volume information.
# TYPE podman_volume_info gauge
podman_volume_info{driver="local",mount_point="/home/navid/.local/share/containers/storage/volumes/vol01/_data",name="vol01"} 1
podman_volume_info{driver="local",mount_point="/home/navid/.local/share/containers/storage/volumes/vol02/_data",name="vol02"} 1
podman_volume_info{driver="local",mount_point="/home/navid/.local/share/containers/storage/volumes/vol03/_data",name="vol03"} 1

# HELP podman_volume_created_seconds Volume creation time in unixtime.
# TYPE podman_volume_created_seconds gauge
podman_volume_created_seconds{name="vol01"} 1.655484915e+09
podman_volume_created_seconds{name="vol02"} 1.655484926e+09
podman_volume_created_seconds{name="vol03"} 1.65548493e+09
```

#### `system`

```shell
# HELP podman_system_api_version Podman system api version.
# TYPE podman_system_api_version gauge
podman_system_api_version{version="4.1.1"} 1

# HELP podman_system_buildah_version Podman system buildahVer version.
# TYPE podman_system_buildah_version gauge
podman_system_buildah_version{version="1.26.1"} 1

# HELP podman_system_conmon_version Podman system conmon version.
# TYPE podman_system_conmon_version gauge
podman_system_conmon_version{version="2.1.0"} 1

# HELP podman_system_runtime_version Podman system runtime version.
# TYPE podman_system_runtime_version gauge
podman_system_runtime_version{version="crun version 1.4.5"} 1
```

#### `disk_usage`

```shell
# HELP podman_disk_usage_containers_reclaimable_bytes Podman disk usage estimate of reclaimable container space (containers not running).
# TYPE podman_disk_usage_containers_reclaimable_bytes gauge
podman_disk_usage_containers_reclaimable_bytes 0

# HELP podman_disk_usage_containers_size_bytes Podman disk usage of containers (sum of container read-write layers).
# TYPE podman_disk_usage_containers_size_bytes gauge
podman_disk_usage_containers_size_bytes 0

# HELP podman_disk_usage_images_reclaimable_bytes Podman disk usage estimate of reclaimable image space (images not used by containers).
# TYPE podman_disk_usage_images_reclaimable_bytes gauge
podman_disk_usage_images_reclaimable_bytes 5.593502e+06

# HELP podman_disk_usage_images_size_bytes Podman disk usage of images (sum of all image layers).
# TYPE podman_disk_usage_images_size_bytes gauge
podman_disk_usage_images_size_bytes 7.045884e+06

# HELP podman_disk_usage_volumes_reclaimable_bytes Podman disk usage estimate of reclaimable local volume space (volumes not used by containers).
# TYPE podman_disk_usage_volumes_reclaimable_bytes gauge
podman_disk_usage_volumes_reclaimable_bytes 32768

# HELP podman_disk_usage_volumes_size_bytes Podman disk usage of local volumes.
# TYPE podman_disk_usage_volumes_size_bytes gauge
podman_disk_usage_volumes_size_bytes 98304
```

## License

Licensed under the [Apache 2.0](LICENSE) license.
