package pdcs

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"go.podman.io/podman/v6/pkg/domain/entities"
	psdefine "go.podman.io/podman/v6/pkg/ps/define"
)

type sizeTestEngine struct {
	entities.ContainerEngine
}

func (sizeTestEngine) ContainerList(context.Context, entities.ContainerListOptions) ([]entities.ListContainer, error) {
	return []entities.ListContainer{
		{ID: "aaaaaaaaaaaa", Names: []string{"first"}},
		{ID: "bbbbbbbbbbbb", Names: []string{"second"}},
	}, nil
}

func setupSizeCache(t *testing.T) {
	t.Helper()
	previous := cntSizeCache.byInstance
	t.Cleanup(func() { cntSizeCache.byInstance = previous })
	cntSizeCache.byInstance = make(map[string]map[string]containerSize)
}

func TestConcurrentContainerSizeRefresh(t *testing.T) {
	setupSizeCache(t)
	instance := PodmanInstance{Name: "test", ContainerEngine: sizeTestEngine{}}
	refresh := func(size int64) {
		sizes := &psdefine.ContainerSize{RwSize: size, RootFsSize: size * 2}
		storeContainerSize(slog.Default(), instance, []entities.ListContainer{
			{ID: "aaaaaaaaaaaa", Size: sizes},
			{ID: "bbbbbbbbbbbb", Size: sizes},
		}, nil)
	}
	refresh(1)
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := int64(2); i <= 100; i++ {
			refresh(i)
		}
	})
	defer wg.Wait()
	for range 100 {
		containers, err := Containers(instance)
		if err != nil {
			t.Fatal(err)
		}
		first, second := containers[0], containers[1]
		if first.RwSize == 0 || first.RwSize != second.RwSize || first.RootFsSize != 2*first.RwSize || first.RootFsSize != second.RootFsSize {
			t.Fatalf("inconsistent container size snapshot: %+v", containers)
		}
	}
}

func TestContainerSizeRefreshEvictsDeletedContainers(t *testing.T) {
	setupSizeCache(t)
	logger := slog.Default()
	local := PodmanInstance{}
	remote := PodmanInstance{Name: "remote"}
	reports := []entities.ListContainer{
		{ID: "aaaaaaaaaaaa", Size: &psdefine.ContainerSize{RwSize: 10}},
		{ID: "bbbbbbbbbbbb", Size: &psdefine.ContainerSize{RwSize: 20}},
	}
	storeContainerSize(logger, local, reports, nil)
	storeContainerSize(logger, remote, reports, nil)
	storeContainerSize(logger, local, reports[1:], nil)

	if _, _, ok := CachedContainerSize(local.Name, reports[0].ID); ok {
		t.Fatal("deleted container still cached")
	}
	if size, _, ok := CachedContainerSize(local.Name, reports[1].ID); !ok || size != 20 {
		t.Fatal("remaining container size lost")
	}
	storeContainerSize(logger, local, nil, nil)
	if _, _, ok := CachedContainerSize(local.Name, reports[1].ID); ok {
		t.Fatal("empty listing did not clear local sizes")
	}
	storeContainerSize(logger, remote, nil, errors.New("listing failed"))
	for _, report := range reports {
		if size, _, ok := CachedContainerSize(remote.Name, report.ID); !ok || size != report.Size.RwSize {
			t.Fatalf("lost remote size for %s", report.ID)
		}
	}
}
