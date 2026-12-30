package pdcs

import (
	"context"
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

func TestConcurrentContainerSizeRefresh(t *testing.T) {
	previous := cntSizeCache.cache
	t.Cleanup(func() { cntSizeCache.cache = previous })
	cntSizeCache.cache = make(map[string]containerSize)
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
