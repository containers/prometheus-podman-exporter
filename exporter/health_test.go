package exporter

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/containers/prometheus-podman-exporter/collector"
	"github.com/containers/prometheus-podman-exporter/pdcs"
	"go.podman.io/common/libnetwork/types"
	"go.podman.io/podman/v6/pkg/domain/entities"
)

type healthNetwork struct {
	entities.ContainerEngine
	err error
}

func (e healthNetwork) NetworkList(context.Context, entities.NetworkListOptions) ([]types.Network, error) {
	return nil, e.err
}

func TestFilteredHealthMetrics(t *testing.T) {
	collector.SetPodmanCollectorState("network", true)
	t.Cleanup(func() { collector.SetPodmanCollectorState("network", false) })
	for _, disabled := range []bool{false, true} {
		instances := []pdcs.PodmanInstance{
			{Name: "a", ContainerEngine: healthNetwork{err: errors.New("offline")}},
			{Name: "b", ContainerEngine: healthNetwork{}},
		}
		h := newHandler(disabled, 0, slog.Default(), instances)
		for _, count := range []string{"1", "2"} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/metrics?collect[]=network", nil))
			body := w.Body.String()
			if w.Code != 200 {
				t.Fatalf("scrape failed: %s", body)
			}
			for _, sample := range []string{
				`podman_instance_up{podman_instance="a"} 0`,
				`podman_instance_up{podman_instance="b"} 1`,
				`podman_api_request_errors_total{operation="network_list",podman_instance="a"} ` + count,
				`podman_api_request_duration_seconds_count{operation="network_list",podman_instance="b"} ` + count,
			} {
				if strings.Contains(body, sample) == disabled {
					t.Errorf("unexpected sample presence: disabled=%v sample=%s", disabled, sample)
				}
			}
		}
	}
}
