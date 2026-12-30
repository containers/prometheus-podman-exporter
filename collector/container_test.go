package collector

import (
	"fmt"
	"testing"

	"github.com/containers/prometheus-podman-exporter/pdcs"
)

func TestIndexContainerStats(t *testing.T) {
	stats := []pdcs.ContainerStat{{ID: "a"}, {ID: "b"}, {ID: "a"}}
	byID := indexContainerStats(stats)
	if byID["a"] != &stats[0] || byID["b"] != &stats[1] {
		t.Fatal("expected each ID to point to its first matching report")
	}
	if byID["missing"] != nil || indexContainerStats(nil)["missing"] != nil {
		t.Fatal("expected nil for a container without stats")
	}
}

func BenchmarkContainerStatsLookup(b *testing.B) {
	for _, n := range []int{100, 1000, 10000} {
		stats := make([]pdcs.ContainerStat, n)
		for i := range stats {
			stats[i].ID = fmt.Sprintf("%012x", i)
		}

		b.Run(fmt.Sprintf("indexed/%d", n), func(b *testing.B) {
			for b.Loop() {
				byID := indexContainerStats(stats)
				for i := range stats {
					if byID[stats[i].ID] == nil {
						b.Fatal("missing stats")
					}
				}
			}
		})
		b.Run(fmt.Sprintf("scan/%d", n), func(b *testing.B) {
			for b.Loop() {
				for i := range stats {
					for j := range stats {
						if stats[i].ID == stats[j].ID {
							break
						}
					}
				}
			}
		})
	}
}
