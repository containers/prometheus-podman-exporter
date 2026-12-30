package pdcs

import (
	"context"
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
		start := func() {
			refresh := func() {
				updateContainerSize(ctx, log, instance)

				if disk && ctx.Err() == nil {
					updateDiskUsage(ctx, instance)
				}
			}
			refresh()
			workers.Go(func() { runTicker(ctx, interval, refresh) })

			if images {
				updateImages(ctx, instance)
				workers.Go(func() { watchImages(ctx, log, instance) })
			}
		}

		pending := instance.pending
		if pending == nil {
			start()

			continue
		}

		workers.Go(func() {
			if !awaitSocket(ctx, log, &instance) {
				return
			}

			instance.pending = nil

			start()
			pending.ready.Store(&instance)
			log.Info("Podman socket connected")
		})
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

			if result.Error != nil {
				logger.Warn("reading Podman event", "err", result.Error)

				continue
			}

			if result.Event != nil && result.Event.Type == events.Image {
				updateImages(ctx, instance)
			}
		}
	}
}

func awaitSocket(ctx context.Context, logger *slog.Logger, instance *PodmanInstance) bool {
	const (
		maxDelay   = 30 * time.Second
		multiplier = 2
	)

	firstErr := instance.pending.initialErr
	if firstErr == nil {
		firstErr = instance.connect(ctx)
		if firstErr == nil {
			return true
		}
	}

	logger.Warn("Podman socket unavailable at startup, retrying in background", "err", firstErr)

	for delay := time.Second; ; delay = min(multiplier*delay, maxDelay) {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(delay):
		}

		err := instance.connect(ctx)
		if err == nil {
			return true
		}

		logger.Warn("Podman socket still unavailable", "err", err)
	}
}
