package pdcs

import (
	"context"
	"strings"
	"time"

	"go.podman.io/common/libnetwork/types"
	"go.podman.io/podman/v6/pkg/domain/entities"
)

// Network implements network's basic information.
type Network struct {
	Name             string
	ID               string
	Driver           string
	NetworkInterface string
	Labels           string
}

type listPrintReports struct {
	types.Network
}

// Networks returns list of networks (Network).
func Networks(instance PodmanInstance) ([]Network, error) {
	networks := make([]Network, 0)

	start := time.Now()
	reports, err := instance.ContainerEngine.NetworkList(context.Background(), entities.NetworkListOptions{})
	instance.health.request("network_list", start, err)

	if err != nil {
		return networks, err
	}

	for _, rep := range reports {
		networks = append(networks, Network{
			Name:             rep.Name,
			ID:               getID(rep.ID),
			Driver:           rep.Driver,
			NetworkInterface: rep.NetworkInterface,
			Labels:           listPrintReports{rep}.labels(),
		})
	}

	return networks, nil
}

func (n listPrintReports) labels() string {
	list := make([]string, 0, len(n.Labels))
	for k, v := range n.Labels {
		list = append(list, k+"="+v)
	}

	return strings.Join(list, ",")
}
