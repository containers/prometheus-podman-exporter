package pdcs

import (
	"context"
	"errors"
	"io"
	"testing"

	"go.podman.io/podman/v6/pkg/domain/entities"
)

type statsTestEngine struct {
	entities.ContainerEngine
	reports chan entities.ContainerStatsReport
}

func (e statsTestEngine) ContainerStats(
	context.Context, []string, entities.ContainerStatsOptions,
) (chan entities.ContainerStatsReport, error) {
	return e.reports, nil
}

func TestContainerStatsReports(t *testing.T) {
	readErr := errors.New("failed to read stats")
	for _, tc := range []struct {
		name    string
		report  *entities.ContainerStatsReport
		wantErr error
	}{
		{"report error", &entities.ContainerStatsReport{Error: readErr}, readErr},
		{"closed without report", nil, io.ErrUnexpectedEOF},
		{"empty report", &entities.ContainerStatsReport{}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reports := make(chan entities.ContainerStatsReport, 1)
			if tc.report != nil {
				reports <- *tc.report
			}
			close(reports)

			stats, err := ContainersStats(PodmanInstance{ContainerEngine: statsTestEngine{reports: reports}})
			if !errors.Is(err, tc.wantErr) || len(stats) != 0 {
				t.Fatalf("got %v, %v; want no stats and error %v", stats, err, tc.wantErr)
			}
		})
	}
}

func TestContainerStatsDeadline(t *testing.T) {
	previous := containerStatsTimeout
	t.Cleanup(func() { containerStatsTimeout = previous })
	containerStatsTimeout = 0
	_, err := ContainersStats(PodmanInstance{ContainerEngine: statsTestEngine{}})
	if !errors.Is(err, ErrDeadline) {
		t.Fatalf("got %v, want ErrDeadline", err)
	}
}
