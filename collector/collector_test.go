package collector

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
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
			ch := make(chan prometheus.Metric, 3)
			if err := c.Update(ch); err != nil {
				t.Error(err)
				return
			}
			if len(ch) != 3 {
				t.Errorf("got %d metrics, want 3", len(ch))
			}
		})
	}
	wg.Wait()
}

func TestPartialInstanceFailure(t *testing.T) {
	failed := errors.New("offline")
	ch := make(chan prometheus.Metric, 3)
	var visited []string
	err := collectInstances(ch, "network", []pdcs.PodmanInstance{{Name: "first"}, {Name: "healthy"}, {Name: "last"}}, func(i pdcs.PodmanInstance) error {
		visited = append(visited, i.Name)
		if i.Name != "healthy" {
			return failed
		}
		return nil
	})
	if !errors.Is(err, failed) || !strings.Contains(err.Error(), "first") || !strings.Contains(err.Error(), "last") || len(visited) != 3 {
		t.Fatalf("visited %v, error %v", visited, err)
	}
	close(ch)
	for _, want := range []float64{0, 1, 0} {
		m := <-ch
		var sample dto.Metric
		if m == nil || m.Write(&sample) != nil || sample.GetGauge().GetValue() != want {
			t.Fatalf("expected instance success %v, got %v", want, &sample)
		}
	}
}
