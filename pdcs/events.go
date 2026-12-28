package pdcs

import (
	"context"
	"log"
	"log/slog"

	"go.podman.io/podman/v6/libpod/events"
	"go.podman.io/podman/v6/pkg/domain/entities"
)

func StartEventStreamer(logger *slog.Logger, instances []PodmanInstance, updateImage bool) {
	var eventOptions entities.EventsOptions

	logger.Info("starting podman event streamer")

	if updateImage {
		logger.Debug("update images")

		for _, instance := range instances {
			updateImages(instance)
		}
	}

	errChannel := make(chan error)
	restartChannel := make(chan bool)

	for {
		eventChannel := make(chan events.ReadResult, 1)
		eventOptions.EventChan = eventChannel
		eventOptions.Stream = true
		eventOptions.Filter = []string{}

		go func() {
			logger.Debug("starting engine event reader")

			for _, instance := range instances {
				err := instance.ContainerEngine.Events(context.Background(), eventOptions)
				if err != nil {
					errChannel <- err
				}
			}
		}()

		go eventReader(logger, instances, eventChannel, errChannel, restartChannel, updateImage)

		<-restartChannel
	}
}

func eventReader(
	logger *slog.Logger,
	instances []PodmanInstance,
	eventChannel chan events.ReadResult,
	errChannel chan error,
	restartChannel chan bool,
	updateImage bool,
) {
	logger.Debug("starting event reader loop")

	for {
		select {
		case event, ok := <-eventChannel:
			if !ok {
				logger.Error("podman received event not ok")

				restartChannel <- true

				return
			}

			if updateImage && event.Event.Type == events.Image {
				logger.Debug("update images")

				for _, instance := range instances {
					updateImages(instance)
				}
			}
		case err := <-errChannel:
			if err != nil {
				log.Fatal(err)
			}
		}
	}
}
