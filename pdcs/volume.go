package pdcs

import (
	"context"
	"time"

	"go.podman.io/podman/v6/pkg/domain/entities"
)

// Volume implements volume's basic information.
type Volume struct {
	Name       string
	Driver     string
	Created    int64
	MountPoint string
}

// Volumes returns list of volumes (Volume).
func Volumes(instance PodmanInstance) ([]Volume, error) {
	volumes := make([]Volume, 0)

	start := time.Now()
	reports, err := instance.ContainerEngine.VolumeList(context.Background(), entities.VolumeListOptions{})
	instance.health.request("volume_list", start, err)

	if err != nil {
		return nil, err
	}

	for _, rep := range reports {
		volumes = append(volumes, Volume{
			Name:       rep.Name,
			Driver:     rep.Driver,
			MountPoint: rep.Mountpoint,
			Created:    rep.CreatedAt.Unix(),
		})
	}

	return volumes, nil
}
