package pdcs

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"time"

	"go.podman.io/podman/v6/libpod/events"
	"go.podman.io/podman/v6/pkg/domain/entities"
)

// StartWorkers primes the caches and returns a wait function for shutdown.
func StartWorkers(
	ctx context.Context, logger *slog.Logger, instances []PodmanInstance,
	interval time.Duration, images, disk bool,
) func() {
	var workers sync.WaitGroup

	for _, instance := range instances {
		log := logger.With("podman_instance", instance.Name)

		start := func(workerCtx context.Context, current PodmanInstance) func() {
			return startCacheWorkers(workerCtx, log, current, interval, images, disk)
		}
		if instance.socket == nil {
			wait := start(ctx, instance)
			workers.Go(wait)

			continue
		}

		var wait func()
		if instance.session != nil {
			wait = startSession(ctx, instance, start)
		}

		workers.Go(func() { superviseSocket(ctx, log, instance, start, wait) })
	}

	return workers.Wait
}

func startCacheWorkers(
	ctx context.Context, logger *slog.Logger, instance PodmanInstance,
	interval time.Duration, images, disk bool,
) func() {
	var workers sync.WaitGroup

	refresh := func() {
		updateContainerSize(ctx, logger, instance)

		if disk && ctx.Err() == nil {
			updateDiskUsage(ctx, instance)
		}
	}
	refresh()
	workers.Go(func() { runTicker(ctx, interval, refresh) })

	if images && ctx.Err() == nil {
		updateImages(ctx, instance)
		workers.Go(func() { watchImages(ctx, logger, instance) })
	}

	return workers.Wait
}

func runTicker(ctx context.Context, interval time.Duration, refresh func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ctx.Err() == nil {
				refresh()
			}
		}
	}
}

func watchImages(ctx context.Context, logger *slog.Logger, instance PodmanInstance) {
	for ctx.Err() == nil {
		err := readEvents(ctx, logger, instance)
		if ctx.Err() != nil {
			return
		}

		if instance.session != nil && (err == nil || transportFailure(err)) {
			instance.updateConnection(io.EOF)

			return
		}

		logger.Warn("Podman event stream ended, reconnecting", "err", err)

		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
			updateImages(ctx, instance)
		}
	}
}

func readEvents(ctx context.Context, logger *slog.Logger, instance PodmanInstance) error {
	ch := make(chan events.ReadResult, 1)

	started := make(chan error, 1)
	go func() {
		started <- instance.ContainerEngine.Events(ctx, entities.EventsOptions{EventChan: ch, Stream: true})
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-started:
			if err != nil {
				return err
			}
		// Remote engines return once the stream has been established.
		case result, ok := <-ch:
			if !ok {
				return nil
			}

			err := handleEvent(ctx, logger, instance, result)
			if err != nil {
				return err
			}
		}
	}
}

func handleEvent(ctx context.Context, logger *slog.Logger, instance PodmanInstance, result events.ReadResult) error {
	if result.Error != nil {
		if instance.session != nil && transportFailure(result.Error) {
			return result.Error
		}

		logger.Warn("reading Podman event", "err", result.Error)

		return nil
	}

	if result.Event != nil && result.Event.Type == events.Image {
		updateImages(ctx, instance)
	}

	return nil
}
