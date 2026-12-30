package pdcs

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.podman.io/podman/v6/pkg/domain/entities"
)

type healthEngine struct {
	entities.ContainerEngine
	err error
}

func (e *healthEngine) ContainerList(context.Context, entities.ContainerListOptions) ([]entities.ListContainer, error) {
	if e.err != nil {
		return nil, e.err
	}
	return []entities.ListContainer{{ID: "a"}, {ID: "b"}}, nil
}

func (e *healthEngine) SystemDf(context.Context, entities.SystemDfOptions) (*entities.SystemDfReport, error) {
	return &entities.SystemDfReport{}, e.err
}

type healthImages struct {
	entities.ImageEngine
	engine *healthEngine
}

func (e healthImages) List(context.Context, entities.ImageListOptions) ([]*entities.ImageSummary, error) {
	return []*entities.ImageSummary{{ID: "a"}}, e.engine.err
}

func TestHealthMetrics(t *testing.T) {
	reg := prometheus.NewPedanticRegistry()
	engine := &healthEngine{}
	instances := []PodmanInstance{{ContainerEngine: engine, ImageEngine: healthImages{engine: engine}, cache: &instanceCache{}}}
	RegisterHealthMetrics(reg, instances)
	instance := instances[0]
	refresh := func() {
		updateContainerSize(t.Context(), slog.Default(), instance)
		updateImages(t.Context(), instance)
		updateDiskUsage(t.Context(), instance)
	}
	values := func() map[string]float64 {
		t.Helper()
		families, err := reg.Gather()
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]float64{}
		for _, family := range families {
			for _, metric := range family.Metric {
				key := family.GetName()
				for _, label := range metric.Label {
					if label.GetName() == "podman_instance" {
						t.Fatal("unexpected instance label on local metrics")
					}
					key += "/" + label.GetValue()
				}
				got[key] = metric.GetGauge().GetValue() + metric.GetCounter().GetValue() + float64(metric.GetHistogram().GetSampleCount())
			}
		}
		return got
	}
	refresh()
	initial := values()
	engine.err = errors.New("offline")
	refresh()
	failed := values()
	engine.err = nil
	refresh()
	recovered := values()
	check := func(data map[string]float64, key string, want float64) {
		t.Helper()
		if got, ok := data[key]; !ok || got != want {
			t.Errorf("%s: got %v (present=%v), want %v", key, got, ok, want)
		}
	}
	check(initial, "podman_instance_up", 1)
	check(failed, "podman_instance_up", 0)
	check(recovered, "podman_instance_up", 1)
	for cache, n := range map[string]float64{"container_size": 2, "image": 1, "disk_usage": 1} {
		stamp := "podman_cache_last_refresh_timestamp_seconds/" + cache
		if initial[stamp] <= 0 || recovered[stamp] < initial[stamp] {
			t.Errorf("invalid timestamp for %s", cache)
		}
		check(failed, stamp, initial[stamp])
		check(initial, "podman_cache_refresh_errors_total/"+cache, 0)
		check(recovered, "podman_cache_refresh_errors_total/"+cache, 1)
		check(recovered, "podman_cache_entries/"+cache, n)
	}
	check(failed, "podman_cache_entries/container_size", 2)
	check(failed, "podman_cache_entries/image", 0)
	check(failed, "podman_cache_entries/disk_usage", 0)
	for _, op := range []string{"container_list_size", "image_list", "system_df"} {
		check(initial, "podman_api_request_errors_total/"+op, 0)
		check(recovered, "podman_api_request_errors_total/"+op, 1)
		check(recovered, "podman_api_request_duration_seconds/"+op, 3)
	}
	instance.statsTimeout = time.Second
	reports := make(chan entities.ContainerStatsReport, 1)
	reports <- entities.ContainerStatsReport{Error: errors.New("stats unavailable")}
	instance.ContainerEngine = statsTestEngine{reports: reports}
	if _, err := ContainersStats(instance); err == nil {
		t.Fatal("expected stats error")
	}
	check(values(), "podman_api_request_errors_total/container_stats", 1)
}
