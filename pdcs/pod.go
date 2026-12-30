package pdcs

import (
	"context"
	"time"

	"go.podman.io/podman/v6/pkg/domain/entities"
)

// Pod implements pod's basic information.
type Pod struct {
	ID              string
	InfraID         string
	Name            string
	Labels          map[string]string
	Created         int64
	State           int
	NumOfContainers int
}

// Pods returns list of pods (Pod).
func Pods(instance PodmanInstance) ([]Pod, error) {
	pods := make([]Pod, 0)

	start := time.Now()
	reports, err := instance.ContainerEngine.PodPs(context.Background(), entities.PodPSOptions{})
	instance.health.request("pod_ps", start, err)

	if err != nil {
		return pods, err
	}

	for _, rep := range reports {
		pods = append(pods, Pod{
			ID:              getID(rep.Id),
			InfraID:         getID(rep.InfraId),
			Name:            rep.Name,
			Labels:          rep.Labels,
			Created:         rep.Created.Unix(),
			NumOfContainers: len(rep.Containers),
			State:           podReporter{rep}.status(),
		})
	}

	return pods, nil
}
