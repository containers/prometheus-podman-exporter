package pdcs

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"sync"
	"time"

	"go.podman.io/podman/v6/libpod/define"
	"go.podman.io/podman/v6/pkg/domain/entities"
)

const (
	nano float64 = 1e+9
)

var (
	cntSizeCache          containerSizeCache
	containerStatsTimeout = time.Second
)

// Container implements container's basic information and its state.
type Container struct {
	ID         string
	PodID      string // if container is part of pod
	PodName    string // if container is part of pod
	Name       string
	Labels     map[string]string
	Image      string
	ImageID    string
	Created    int64
	Started    int64
	Exited     int64
	ExitCode   int32
	Ports      string
	State      int
	Health     int
	RwSize     int64
	RootFsSize int64
}

// ContainerStat implements container's stat.
type ContainerStat struct {
	ID               string
	Name             string
	PIDs             uint64
	CPU              float64
	CPUSystem        float64
	MemUsage         uint64
	MemLimit         uint64
	NetInput         uint64
	NetOutput        uint64
	NetInputDropped  uint64
	NetInputErrors   uint64
	NetInputPackets  uint64
	NetOutputDropped uint64
	NetOutputErrors  uint64
	NetOutputPackets uint64
	BlockInput       uint64
	BlockOutput      uint64
}

type containerSizeCache struct {
	cacheLock sync.Mutex
	cache     map[string]containerSize // Immutable once published.
}

type containerSize struct {
	rwSize     int64
	rootFsSize int64
}

// Containers returns list of containers (Container).
func Containers(instance PodmanInstance) ([]Container, error) {
	containers := make([]Container, 0)

	reports, err := instance.ContainerEngine.ContainerList(
		pdcsContext,
		entities.ContainerListOptions{All: true, Pod: true},
	)
	if err != nil {
		return nil, err
	}

	cntSizeCache.cacheLock.Lock()
	cacheSizeInfo := cntSizeCache.cache
	cntSizeCache.cacheLock.Unlock()

	for _, rep := range reports {
		var (
			rwSize     int64
			rootFsSize int64
		)

		cntID := getID(rep.ID)
		cacheID := getCacheID(instance.Name, rep.ID)

		cntSizeInfo, ok := cacheSizeInfo[cacheID]
		if ok {
			rwSize = cntSizeInfo.rwSize
			rootFsSize = cntSizeInfo.rootFsSize
		}

		cntStatedAt := rep.StartedAt
		cntExitedAt := rep.ExitedAt

		if cntStatedAt < 0 {
			cntStatedAt = -1
		}

		if cntExitedAt < 0 {
			cntExitedAt = -1
		}

		containers = append(containers, Container{
			ID:         cntID,
			PodID:      getID(rep.Pod),
			PodName:    rep.PodName,
			Name:       rep.Names[0],
			Image:      rep.Image,
			ImageID:    getID(rep.ImageID),
			Created:    rep.Created.Unix(),
			Started:    cntStatedAt,
			Exited:     cntExitedAt,
			ExitCode:   rep.ExitCode,
			State:      conReporter{rep}.state(),
			Health:     conReporter{rep}.health(),
			Ports:      conReporter{rep}.ports(),
			Labels:     rep.Labels,
			RwSize:     rwSize,
			RootFsSize: rootFsSize,
		})
	}

	return containers, nil
}

// ContainersStats returns list of containers stats (ContainerStat).
func ContainersStats(instance PodmanInstance) ([]ContainerStat, error) {
	stat := make([]ContainerStat, 0)

	ctx, cancel := context.WithTimeout(pdcsContext, containerStatsTimeout)

	defer cancel()

	reports, err := instance.ContainerEngine.ContainerStats(
		ctx,
		[]string{},
		entities.ContainerStatsOptions{Stream: false, Interval: 1})
	if err != nil {
		return stat, err
	}

	var statReport []define.ContainerStats

	select {
	case <-ctx.Done():
		return nil, ErrDeadline
	case report, ok := <-reports:
		if !ok {
			if ctx.Err() != nil {
				return nil, ErrDeadline
			}

			return nil, fmt.Errorf("container stats channel closed before first report: %w", io.ErrUnexpectedEOF)
		}

		if report.Error != nil {
			return nil, fmt.Errorf("reading container stats: %w", report.Error)
		}

		statReport = report.Stats
	}

	for _, rep := range statReport {
		var (
			netInput         uint64
			netInputDropped  uint64
			netInputErrors   uint64
			netInputPackets  uint64
			netOutput        uint64
			netOutputDropped uint64
			netOutputErrors  uint64
			netOutputPackets uint64
		)

		for _, net := range rep.Network {
			netInput += net.RxBytes
			netInputDropped += net.RxDropped
			netInputErrors += net.RxErrors
			netInputPackets += net.RxPackets
			netOutput += net.TxBytes
			netOutputDropped += net.TxDropped
			netOutputErrors += net.TxErrors
			netOutputPackets += net.TxPackets
		}

		stat = append(stat, ContainerStat{
			ID:               getID(rep.ContainerID),
			Name:             rep.Name,
			PIDs:             rep.PIDs,
			CPU:              float64(rep.CPUNano) / nano,
			CPUSystem:        float64(rep.CPUSystemNano) / nano,
			MemUsage:         rep.MemUsage,
			MemLimit:         rep.MemLimit,
			NetInput:         netInput,
			NetInputDropped:  netInputDropped,
			NetInputErrors:   netInputErrors,
			NetInputPackets:  netInputPackets,
			NetOutput:        netOutput,
			NetOutputDropped: netOutputDropped,
			NetOutputErrors:  netOutputErrors,
			NetOutputPackets: netOutputPackets,
			BlockInput:       rep.BlockInput,
			BlockOutput:      rep.BlockOutput,
		})
	}

	return stat, nil
}

// StartCacheSizeTicker starts container cache refresh routine.
func StartCacheSizeTicker(logger *slog.Logger, instances []PodmanInstance, duration time.Duration) {
	logger.Info("starting container size cache ticker", "duration", duration)
	logger.Info("update container size cache")

	for _, instance := range instances {
		updateContainerSize(logger, instance)
	}

	ticker := time.NewTicker(duration)

	go func() {
		for {
			<-ticker.C
			logger.Info("update container size cache")

			for _, instance := range instances {
				updateContainerSize(logger, instance)
			}
		}
	}()
}

// SetContainerStatsTimeout configures how long container statistics collection may take.
func SetContainerStatsTimeout(logger *slog.Logger, timeout time.Duration) {
	logger.Info("container stat timeout", "duration", timeout)

	containerStatsTimeout = timeout
}

func updateContainerSize(logger *slog.Logger, instance PodmanInstance) {
	reports, err := instance.ContainerEngine.ContainerList(
		pdcsContext,
		entities.ContainerListOptions{All: true, Pod: false, Size: true},
	)

	storeContainerSize(logger, instance, reports, err)
}

// storeContainerSize updates the container size cache from a size listing.
// A failed listing is logged and the last known sizes are kept, so that a
// transient error does not hide the containers from the container collector.
func storeContainerSize(logger *slog.Logger, instance PodmanInstance, reports []entities.ListContainer, err error) {
	if err != nil {
		logger.Warn("failed to update container size cache, keeping last known sizes", "error", err)

		return
	}

	cntSizeCache.cacheLock.Lock()
	defer cntSizeCache.cacheLock.Unlock()

	// Scrapes may still be reading the previous snapshot without the lock.
	next := maps.Clone(cntSizeCache.cache)

	for _, cnt := range reports {
		cacheID := getCacheID(instance.Name, cnt.ID)

		var cntSz containerSize

		if cnt.Size != nil {
			cntSz.rwSize = cnt.Size.RwSize
			cntSz.rootFsSize = cnt.Size.RootFsSize
		}

		next[cacheID] = cntSz
	}

	cntSizeCache.cache = next
}
