package pdcs

import (
	"context"
	"io"
	"log"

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
}

var pdcsContext = context.Background()

// SetupRegistry will initialize podman registry.
func SetupRegistry(sockets map[string]string) []PodmanInstance {
	// disable logrus output
	logrus.SetOutput(io.Discard)

	var instances []PodmanInstance

	if len(sockets) == 0 {
		// use libpod
		registry.PodmanConfig()

		containerEngine, err := registry.NewContainerEngine(&cobra.Command{}, []string{})
		if err != nil {
			log.Fatal(err)
		}

		imageEngine, err := registry.NewImageEngine(&cobra.Command{}, []string{})
		if err != nil {
			log.Fatal(err)
		}

		instances = []PodmanInstance{
			{Name: "", ContainerEngine: containerEngine, ImageEngine: imageEngine},
		}
	} else {
		// use podman socket
		instances = make([]PodmanInstance, len(sockets))

		i := 0

		for instance, socket := range sockets {
			ctx, err := bindings.NewConnection(
				pdcsContext,
				socket,
			)
			if err != nil {
				log.Fatal(err)
			}

			instances[i] = PodmanInstance{
				Name:            instance,
				ContainerEngine: &tunnel.ContainerEngine{ClientCtx: ctx},
				ImageEngine:     &tunnel.ImageEngine{ClientCtx: ctx},
			}
			i++
		}
	}

	// init Reps map
	imageReps = make(map[string]*ImageReport)
	diskUsageReps = make(map[string]*diskUsageReport)

	for _, instance := range instances {
		imageReps[instance.Name] = &ImageReport{}
		diskUsageReps[instance.Name] = &diskUsageReport{}
	}

	cntSizeCache.byInstance = make(map[string]map[string]containerSize)

	return instances
}

func GetContext() context.Context {
	return pdcsContext
}
