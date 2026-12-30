package pdcs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"
)

// One session owns the engines and workers for a single successful handshake.
type socketSession struct {
	mu        sync.Mutex
	done      <-chan struct{}
	cancel    context.CancelFunc
	closeIdle func()
}

func (s *socketSession) active() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

func transportFailure(err error) bool {
	var networkError net.Error

	return !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) &&
		(errors.As(err, &networkError) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF))
}

func (i *PodmanInstance) recordRequest(operation string, start time.Time, err error) {
	i.health.request(operation, start, err)
	i.updateConnection(err)
}

func (i *PodmanInstance) updateConnection(err error) {
	if i.session != nil {
		i.session.mu.Lock()
		defer i.session.mu.Unlock()
		// An in-flight scrape may finish after a replacement has been published.
		if !i.session.active() {
			return
		}
	}

	if i.health != nil {
		if err == nil {
			i.health.up.Set(1)
		} else {
			i.health.up.Set(0)
		}
	}

	if i.session != nil && err != nil && transportFailure(err) {
		i.session.cancel()
	}
}

type startWorkers func(context.Context, PodmanInstance) func()

func startSession(ctx context.Context, instance PodmanInstance, start startWorkers) func() {
	workerCtx, stop := context.WithCancel(ctx)
	wait := start(workerCtx, instance)
	instance.socket.ready.Store(&instance)

	return func() {
		select {
		case <-ctx.Done():
			instance.session.cancel()
		case <-instance.session.done:
		}

		instance.socket.ready.Store(nil)
		stop()
		wait()
		instance.session.closeIdle()
	}
}

func superviseSocket(
	ctx context.Context, logger *slog.Logger, instance PodmanInstance, start startWorkers, wait func(),
) {
	const (
		maxDelay   = 30 * time.Second
		multiplier = 2
	)

	delay := time.Second
	err := instance.socket.initialErr

	for {
		if wait != nil {
			wait()
			wait = nil
			err = errSocketUnavailable
			delay = time.Second
		}

		if ctx.Err() != nil {
			return
		}

		if err != nil {
			logger.Warn("Podman socket unavailable, retrying", "err", err, "delay", delay)

			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}

			delay = min(multiplier*delay, maxDelay)
		}

		err = instance.connect(ctx)
		if err == nil {
			wait = startSession(ctx, instance, start)

			logger.Info("Podman socket connected")
		}
	}
}
