package collector

import (
	"log/slog"
	"testing"

	"github.com/containers/prometheus-podman-exporter/pdcs"
	"github.com/prometheus/client_golang/prometheus"
)

type resourceMetrics struct {
	instances []string
	container *containerCollector
	image     *imageCollector
	pod       *podCollector
}

func (resourceMetrics) Describe(chan<- *prometheus.Desc) {}

func (r resourceMetrics) Collect(ch chan<- prometheus.Metric) {
	for _, instance := range r.instances {
		labels := map[string]string{"team": "test"}
		if instance != "" {
			labels["podman.instance"] = "custom"
		}
		r.container.collectContainer(ch, instance, pdcs.Container{ID: "same", Labels: labels}, &pdcs.ContainerStat{})
		r.image.collectImage(ch, instance, pdcs.Image{ID: "same", Labels: labels})
		r.pod.collectPod(ch, instance, pdcs.Pod{ID: "same", Labels: labels})
	}
}

func TestResourceInstanceLabels(t *testing.T) {
	oldStore, oldEnhance := storeLabels, enhanceAllMetrics
	t.Cleanup(func() { storeLabels, enhanceAllMetrics = oldStore, oldEnhance })
	storeLabels = true
	logger := slog.Default()
	container, err := NewContainerStatsCollector(logger, nil)
	if err != nil {
		t.Fatal(err)
	}
	image, err := NewImageStatsCollector(logger, nil)
	if err != nil {
		t.Fatal(err)
	}
	pod, err := NewPodStatsCollector(logger, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, enhance := range []bool{false, true} {
		enhanceAllMetrics = enhance
		for _, instances := range [][]string{{""}, {"host1", "host2"}} {
			registry := prometheus.NewRegistry()
			registry.MustRegister(resourceMetrics{instances, container.(*containerCollector), image.(*imageCollector), pod.(*podCollector)})
			families, err := registry.Gather()
			if err != nil {
				t.Fatal(err)
			}
			if len(families) != 31 {
				t.Fatalf("got %d metric families, want 24 container, 3 image and 4 pod", len(families))
			}
			for _, family := range families {
				seen := map[string]bool{}
				for _, metric := range family.Metric {
					name := ""
					for _, label := range metric.Label {
						if label.GetName() == labelInstance {
							name = label.GetValue()
							if name == "" {
								t.Errorf("%s: unexpected empty instance label", family.GetName())
							}
						}
					}
					seen[name] = true
				}
				for _, instance := range instances {
					if !seen[instance] {
						t.Errorf("%s: missing instance %q (enhanced=%t)", family.GetName(), instance, enhance)
					}
				}
			}
		}
	}
}
