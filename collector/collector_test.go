package collector

import (
	"context"
	"log/slog"
	"sync"
	"testing"

	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/client_golang/prometheus"
	"go.podman.io/common/libnetwork/types"
	"go.podman.io/podman/v6/pkg/domain/entities"
)

type networkEngine struct {
	entities.ContainerEngine
}

func (networkEngine) NetworkList(context.Context, entities.NetworkListOptions) ([]types.Network, error) {
	return []types.Network{{Name: "test", ID: "0123456789abcdef"}}, nil
}

// Run with -race to catch descriptor writes shared by overlapping scrapes.
func TestConcurrentUpdates(t *testing.T) {
	c, err := NewNetworkStatsCollector(slog.Default(), []pdcs.PodmanInstance{
		{ContainerEngine: networkEngine{}},
		{Name: "remote", ContainerEngine: networkEngine{}},
	})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			ch := make(chan prometheus.Metric, 2)
			if err := c.Update(ch); err != nil {
				t.Error(err)
				return
			}
			if len(ch) != 2 {
				t.Errorf("got %d network metrics, want 2", len(ch))
			}
		})
	}
	wg.Wait()
}
