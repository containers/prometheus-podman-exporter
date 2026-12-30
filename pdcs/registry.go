package pdcs

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"go.podman.io/podman/v6/cmd/podman/registry"
	"go.podman.io/podman/v6/pkg/bindings"
	"go.podman.io/podman/v6/pkg/domain/entities"
	"go.podman.io/podman/v6/pkg/domain/infra/tunnel"
)

type PodmanInstance struct {
	Name            string
	ContainerEngine entities.ContainerEngine
	ImageEngine     entities.ImageEngine
	health          *healthMetrics
	cache           *instanceCache
	statsTimeout    time.Duration
}

type instanceCache struct {
	sizes  containerSizeCache
	images ImageReport
	disk   diskUsageReport
}

// SetupRegistry retains the original startup API for callers using default settings.
func SetupRegistry(sockets map[string]string) []PodmanInstance {
	instances, err := NewRegistry(context.Background(), sockets, time.Second)
	if err != nil {
		panic(err)
	}

	return instances
}

// NewRegistry initializes independent engines and caches for this exporter.
func NewRegistry(ctx context.Context, sockets map[string]string, timeout time.Duration) ([]PodmanInstance, error) {
	// disable logrus output
	logrus.SetOutput(io.Discard)

	var instances []PodmanInstance

	if len(sockets) == 0 {
		// use libpod
		registry.PodmanConfig()

		containerEngine, err := registry.NewContainerEngine(&cobra.Command{}, []string{})
		if err != nil {
			return nil, err
		}

		imageEngine, err := registry.NewImageEngine(&cobra.Command{}, []string{})
		if err != nil {
			return nil, err
		}

		instances = []PodmanInstance{
			{Name: "", ContainerEngine: containerEngine, ImageEngine: imageEngine},
		}
	} else {
		// use podman socket
		instances = make([]PodmanInstance, len(sockets))

		i := 0

		for instance, socket := range sockets {
			clientCtx, err := bindings.NewConnection(ctx, socket)
			if err != nil {
				return nil, fmt.Errorf("connecting to Podman instance %q: %w", instance, err)
			}

			instances[i] = PodmanInstance{
				Name:            instance,
				ContainerEngine: &tunnel.ContainerEngine{ClientCtx: clientCtx},
				ImageEngine:     &tunnel.ImageEngine{ClientCtx: clientCtx},
			}
			i++
		}
	}

	for i := range instances {
		instances[i].cache = &instanceCache{}
		instances[i].statsTimeout = timeout
	}

	return instances, nil
}
