package pdcs

import (
	"context"
	"strings"
	"time"

	"go.podman.io/podman/v6/libpod/define"
)

// System implements podman system information.
type System struct {
	Podman  string
	Runtime string
	Conmon  string
	Buildah string
}

type reportInfo struct {
	*define.Info
}

// SystemInfo return system information (System).
func SystemInfo(instance PodmanInstance) (System, error) {
	var sysinfo System

	start := time.Now()
	report, err := instance.ContainerEngine.Info(context.Background())
	instance.health.request("info", start, err)

	if err != nil {
		return sysinfo, err
	}

	sysinfo.Podman = report.Version.APIVersion
	sysinfo.Runtime = reportInfo{report}.runtimeVersion()
	sysinfo.Conmon = reportInfo{report}.conmonVersion()
	sysinfo.Buildah = report.Host.BuildahVersion

	return sysinfo, nil
}

func (r reportInfo) runtimeVersion() string {
	runtime, _, _ := strings.Cut(r.Host.OCIRuntime.Version, ":")
	// runtime := strings.Split(r.Host.OCIRuntime.Version, ":")[0]
	runtime = strings.ReplaceAll(runtime, "commit", "")
	runtime, _, _ = strings.Cut(runtime, "\n")
	// runtime = strings.Split(runtime, "\n")[0]

	return runtime
}

func (r reportInfo) conmonVersion() string {
	// conmonVersion := strings.Split(r.Host.Conmon.Version, ",")[0]
	conmonVersion, _, _ := strings.Cut(r.Host.Conmon.Version, ",")
	conmonVersion = strings.ReplaceAll(conmonVersion, "conmon version", "")
	conmonVersion = strings.TrimSpace(conmonVersion)

	return conmonVersion
}
